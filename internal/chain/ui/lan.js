(() => {
  "use strict";
  const el=id=>document.getElementById(id);
  const h=value=>String(value).replace(/[&<>"']/g,ch=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"})[ch]);
  const t=(en,zh)=>chinese?zh:en;
  const check=ok=>{if(!ok)throw new Failure("invalid")};
  class Failure extends Error {constructor(code){super(String(code));this.code=code}}
  const integer=n=>Number.isSafeInteger(n)&&n>=0;
  const text=v=>typeof v==="string"&&v.length>0&&v.length<=512;
  const list=v=>{if(v==null)return [];check(Array.isArray(v));return v};
  const strings=v=>{const items=list(v);check(items.every(text));return [...new Set(items)]};
  const copyDevice=row=>({exit:row.exit,services:[...row.services].sort(),domains:[...row.domains].sort()});
  const same=(a,b)=>JSON.stringify(copyDevice(a))===JSON.stringify(copyDevice(b));
  const portLabel=n=>/^\d+$/.test(n)?"P"+n:n;
  const exitName=id=>id==="direct"?t("Hub egress","服务器直出"):id==="proxy-seller"?"Proxy-Seller":id==="webshare"?"Webshare":id;
  const status=s=>s.active?t("Carrying traffic","已接管"):t("No live traffic","未接管");
  const perPage=8;
  let chinese=false,busy=false,session=null,sites=[],site="",error="",message="",pending=null;
  // Each browser tab keeps its own drafts in memory. No client identifiers,
  // settings or authentication material are written to persistent storage.
  const records=new Map();
  const selectedSite=()=>sites.find(entry=>entry.id===site);
  const record=()=>records.get(site);
  const plan=()=>record()?.plan;
  const currentPort=()=>plan()?.ports.find(row=>row.port===record().port);
  const currentEdit=()=>record()?.edits.get(record().port);
  const current=()=>currentEdit()?.device||currentPort();
  const authorized=()=>session?.role==="owner" && session.lanAvailable===true;
  const writable=()=>authorized() && selectedSite()?.online && selectedSite().canWrite && !error && !!plan();
  const dirty=edit=>Boolean(edit && (edit.conflict || edit.input || !same(edit.base,edit.device)));
  const dirtySite=r=>[...r.edits.values()].some(dirty);
  const unsaved=()=>[...records.values()].some(dirtySite);
  const hostSet=(snapshot,d)=>{
    const active=new Set(d.services);
    return new Set([...d.domains,...snapshot.catalog.filter(s=>active.has(s.id)).flatMap(s=>s.domains)]);
  };
  const availableExits=p=>p.ports.every(row=>row.exits.includes(row.exit));
  const footerNotice=()=>t("An outage keeps the selected exit. This page never switches routes or retries writes automatically.",
    "线路故障时保持原出口。页面不会自动换线或重试写入。");

  function readPlan(raw,id){
    check(raw?.site===id && integer(raw.version) && raw.version>0 && integer(raw.appliedVersion) &&
      raw.appliedVersion<=raw.version && typeof raw.previous==="boolean" && typeof raw.canPublish==="boolean" &&
      typeof raw.trunkConnected==="boolean");
    const groups=items=>{
      const known=new Set();
      return list(items).map(s=>{
        check(text(s?.id)&&!known.has(s.id)&&text(s.name));
        known.add(s.id);
        const domains=strings(s.domains);
        check(domains.length>0);
        return {id:s.id,name:s.name,domains};
      });
    };
    const catalog=groups(raw.catalog), extensions=groups(raw.extensions), ids=new Set();
    const ports=list(raw.ports).map(row=>{
      check(text(row?.port)&&!ids.has(row.port)&&typeof row.active==="boolean"&&text(row.exit));
      ids.add(row.port);
      const services=strings(row.services),domains=strings(row.domains);
      check(domains.length<=128 && services.every(name=>catalog.some(s=>s.id===name)));
      return {port:row.port,exit:row.exit,active:row.active,exits:strings(row.exits),services,domains};
    });
    check(ports.length>0);
    return {...raw,ports,catalog,extensions};
  }

  async function request(path,body){
    const controller=new AbortController();
    const timer=setTimeout(()=>controller.abort(),30000);
    try{
      const options={method:body?"POST":"GET",mode:"same-origin",referrerPolicy:"same-origin",
        redirect:"error",cache:"no-store",credentials:"same-origin",signal:controller.signal,
        headers:{Accept:"application/json"}};
      if(body){
        check(authorized()&&text(session.csrf));
        options.headers["Content-Type"]="application/json";
        options.headers["X-CSRF-Token"]=session.csrf;
        options.body=JSON.stringify(body);
      }
      const response=await fetch("/api/"+path,options);
      if(!response.ok)throw new Failure(response.status);
      return await response.json();
    }finally{clearTimeout(timer)}
  }

  function handleFailure(e,writing){
    const code=e instanceof Failure?e.code:0;
    if(code===401||code===403){session=null;sites=[];error=String(code)}
    else if(code===409)error="conflict";
    else if(code===400)error="invalid";
    else error=writing?"uncertain":"offline";
  }

  function announce(){
    const feedback={
      "401":t("Sign in to the server in another tab, then refresh here. Keep this page open to retain your edits.",
        "请在新标签页登录服务器，再返回此页刷新。保持当前页打开以保留编辑。"),
      "403":t("The server owner must enable LAN management and sign in. No settings are displayed.",
        "请由所有者启用局域网管理并登录。当前不显示网关设置。"),
      offline:t("Cannot confirm gateway status. The last selection is retained. Refresh to check again.",
        "无法核实网关状态，保留上次选择。请手动刷新核对。"),
      conflict:t("The gateway revision changed. Your edits are here. Refresh to compare before saving.",
        "网关版本已变化，当前编辑仍保留。请先刷新比较。"),
      invalid:t("The gateway could not validate this request. Your edits are retained. Refresh before continuing.",
        "网关未能确认请求。已保留当前编辑，请先刷新核对。"),
      uncertain:t("The write was not confirmed. It may have reached the gateway. Nothing was retried. Refresh to compare before acting.",
        "写入结果未确认，网关可能已收到请求。没有自动重试，请手动刷新核对。")
    };
    const notices={
      saved:t("Port draft saved. Publishing is a separate step.","已保存该端口草案。发布需单独确认。"),
      published:t("Gateway confirmed the loaded version. Check live traffic separately.","网关已确认加载版本，实际流量需单独核对。"),
      restored:t("Previous settings saved as a new draft. Live traffic is unchanged.","上一版已恢复为新草案，实际流量未改变。"),
      kept:t("Local edits retained. Review changes before saving.","已保留本地编辑，保存前请核对变化。")
    };
    const box=el("message");
    box.className=error?"problem":"";
    box.textContent=busy?t("Waiting for the server…","正在等待服务器响应…"):(feedback[error]||notices[message]||"");
    if(!busy && (error==="401"||error==="403")){
      const login=document.createElement("a");
      login.href="/"; login.target="_blank"; login.rel="noopener noreferrer";
      login.textContent=t("Open server","打开服务器");
      box.append(login);
    }
    box.hidden=!box.textContent;
    box.setAttribute("role",error?"alert":"status");
  }

  function setBusy(value){
    busy=value;
    el("workspace").inert=busy;
    el("workspace").setAttribute("aria-busy",String(busy));
    el("refresh").disabled=busy;
    el("language").disabled=busy;
    announce();
  }
  function install(next){
    const r=records.get(next.site)||{edits:new Map(),port:next.ports[0].port,tab:"services",search:"",page:0};
    for(const [id,edit] of r.edits){
      const incoming=next.ports.find(p=>p.port===id);
      if(!dirty(edit)){r.edits.delete(id);continue}
      if(!incoming){edit.conflict=true;continue}
      if(same(incoming,edit.device) || same(edit.base,edit.device)){
        edit.base=copyDevice(incoming);
        edit.device=copyDevice(incoming);
        edit.conflict=false;
        if(!edit.input)r.edits.delete(id);
      }else edit.conflict=!same(edit.base,incoming);
    }
    r.plan=next;
    if(!next.ports.some(p=>p.port===r.port))r.port=next.ports[0].port;
    records.set(next.site,r);
  }

  async function read(id=site){
    if(busy)return;
    message="";error="";
    setBusy(true);
    try {
      const who=await request("session");
      if(who?.role!=="owner"||who.lanAvailable!==true||!text(who.csrf))throw new Failure(403);
      session=who;
      const latest=await request("lan/sites"), ids=new Set();
      check(Array.isArray(latest.sites));
      for(const s of latest.sites){
        check(text(s?.id)&&text(s.name)&&!ids.has(s.id)&&typeof s.online==="boolean"&&typeof s.canWrite==="boolean");
        ids.add(s.id);
      }
      sites=latest.sites;
      site=id || sites.find(s=>s.online)?.id || sites[0]?.id || "";
      if(sites.length && !selectedSite())error="offline";
      else if(selectedSite()?.online)install(readPlan(await request("lan/state",{site}),site));
      else if(site)error="offline";
    }catch(e){handleFailure(e,false)}
    finally{setBusy(false);render()}
  }

  function permit(action){
    if(!writable() || busy)return false;
    const p=plan(),r=record(),edit=currentEdit();
    if(action==="save")return dirty(edit) && !edit.conflict && !edit.input && currentPort().exits.includes(edit.device.exit) &&
      edit.device.services.every(id=>p.catalog.some(s=>s.id===id));
    if(dirtySite(r))return false;
    if(action==="undo")return p.previous;
    return action==="publish" && p.canPublish && availableExits(p) && p.version!==p.appliedVersion;
  }
  async function write(action){
    if(!permit(action))return;
    const version=plan().version,port=record().port,device=copyDevice(current());
    const body=action==="save"?{site,version,port,device}:{site,version,confirm:true};
    message="";setBusy(true);
    try{
      const next=readPlan(await request("lan/"+action,body),site);
      if(action==="publish")check(next.appliedVersion===version && next.version===version);
      else check(next.version===version+1);
      if(action==="save")check(next.ports.some(p=>p.port===port && same(p,device)));
      install(next);
      message={save:"saved",publish:"published",undo:"restored"}[action];
    }catch(e){handleFailure(e,true)}
    finally{setBusy(false);render()}
  }

  const button=(id,action,label,css="",disabled=false)=>`<button type="button"${id?` id="${id}"`:""} data-act="${action}" class="${css}"${disabled?" disabled":""}>${h(label)}</button>`;
  const portName=(s,n)=>`${h(portLabel(n))} · ${h(s.name)}`;
  function removedPorts(){
    const r=record();
    return [...r.edits].filter(([key,e])=>dirty(e)&&!r.plan.ports.some(p=>p.port===key))
      .map(([key,e])=>`<details class="detached attention"><summary>${h(portLabel(key))} · ${t("Port unavailable. Edits retained.","端口暂不可用，已保留编辑。")}</summary>
        <p>${t("Check the gateway inventory. These edits cannot be saved unless this port returns. You can copy them before discarding.",
          "请核对网关端口，此端口恢复前不能保存。放弃前可以复制以下内容。")}</p>
        <pre>${h(JSON.stringify({...e.device,pendingHost:e.input},null,2))}</pre>
        <button type="button" data-act="discard-missing" data-port="${h(key)}">${t("Discard this port’s edits","放弃该端口编辑")}</button>
      </details>`).join("");
  }
  function gateway(){
    const p=plan(),r=record(),s=selectedSite();
    const options=sites.map(entry=>`<option value="${h(entry.id)}"${entry.id===site?" selected":""}>${h(entry.name)}${entry.online?"":t(" · Offline"," · 离线")}${records.get(entry.id)&&dirtySite(records.get(entry.id))?" *":""}</option>`).join("");
    return `<section class="card gateway">
      <label>${t("Gateway","网关")}<select id="site">${!s?`<option value="" disabled selected>${t("Choose a gateway","选择网关")}</option>`:""}${options}</select></label>
      <div class="meta"><span id="connection" class="badge ${error?"warn":"on"}">${error?t("Unverified","待核对"):t("Online","在线")}</span>
        ${s&&!s.canWrite?`<span class="badge">${t("Read only","只读")}</span>`:""}
        ${p?`<span class="small">${p.trunkConnected?t("Trunk connected","汇聚已接线"):t("Trunk disconnected","汇聚未接线")}</span>
          <span class="badge">${t("Draft","草案")} v${p.version}</span>
          <span class="badge blue" id="loaded">${p.appliedVersion?
            (error?t("Last loaded","上次加载"):t("Loaded","已加载"))+" v"+p.appliedVersion:t("No policy loaded","未加载策略")}</span>`:""}
      </div>
      ${p?`<div id="ports" role="group" aria-label="${t("Ports","端口")}">
        ${p.ports.map(row=>{
          const edit=r.edits.get(row.port);
          return `<button type="button" class="port" data-act="port" data-port="${h(row.port)}" aria-pressed="${r.port===row.port}">
            <span class="row"><b>${h(portLabel(row.port))}</b>${dirty(edit)?`<span class="pending">${t("Unsaved","未保存")}</span>`:""}</span>
            <span class="name">${h(exitName(edit?.device.exit||row.exit))}</span>
            <small class="${row.active&&!error?"active":""}">${error?t("Last report · ","上次记录 · "):""}${status(row)}</small></button>`;
        }).join("")}
      </div><p class="small">${t("Port cards show draft exits. A loaded policy does not confirm end-to-end access.",
        "卡片展示端口草案出口。网关已加载策略不代表端到端连接已通过验证。")}</p>`:""}
    </section>`;
  }

  function diff(row,d){
    const name=id=>plan().catalog.find(s=>s.id===id)?.name||id;
    const lines=[];
    if(d.exit!==row.exit)lines.push(exitName(row.exit)+" → "+exitName(d.exit));
    for(const key of ["services","domains"]){
      const show=key==="services"?name:v=>v;
      for(const v of d[key])if(!row[key].includes(v))lines.push("+ "+show(v));
      for(const v of row[key])if(!d[key].includes(v))lines.push("− "+show(v));
    }
    return lines;
  }
  function side(){
    const p=plan(),row=currentPort(),value=current(),edit=currentEdit();
    const lines=diff(row,value);
    const bound=row.exits.includes(value.exit);
    const selected=[...new Set([value.exit,...row.exits])];
    const options=selected.map(id=>`<option value="${h(id)}"${id===value.exit?" selected":""}${row.exits.includes(id)?"":" disabled"}>${h(exitName(id))}${row.exits.includes(id)?"":t(" · Unassigned"," · 未绑定")}</option>`).join("");
    const other=[...record().edits].filter(([k,e])=>k!==row.port&&dirty(e)).map(([k])=>portLabel(k));
    return `<aside class="side card">
      <div class="row"><h2>${h(portLabel(row.port))} · ${t("Routing","端口分流")}</h2>
      <span class="badge ${dirty(edit)?"warn":""}" id="edit-state">${dirty(edit)?t("Unsaved","未保存"):t("Saved draft","已保存草案")}</span></div>
      <div>
        <label>${t("Default exit","默认出口")}<select id="exit"${writable()?"":" disabled"}>${options}</select></label>
        ${!bound?`<p class="pending">${t("Choose a bound exit before saving.","保存前请选择已绑定出口。")}</p>`:""}
        ${edit?.conflict?`<div id="conflict" class="attention">${t("The saved settings on this port changed. Compare below and choose which edits to keep.","该端口的已保存配置已变化。请核对下方差异并选择保留的版本。")}
          ${button("keep","keep",t("Keep local edits","保留本地修改"),"",!writable())}</div>`:""}
        <details id="changes"${(el("changes")?.open||edit?.conflict)?" open":""}>
          <summary>${t("Review changes","变化预览")} · ${lines.length}</summary>
          <ul>${lines.length?lines.map(line=>`<li>${h(line)}</li>`).join(""):`<li>${t("Matches the saved port settings.","与已保存的端口配置一致。")}</li>`}</ul>
        </details>
        ${button("save","save",t("Save port draft","保存当前端口草案"),"primary",!permit("save"))}
        ${dirty(edit)?`<div class="row">${button("discard","discard",t("Use saved settings","使用已保存配置"),"quiet")}</div>`:""}
        ${edit?.input?`<p class="small">${t("Add the typed hostname or clear the input before saving.","请先添加已填域名或清空输入框。")}</p>`:""}
        ${other.length?`<p class="pending">${t("Also unsaved","其他未保存端口")} · ${h(other.join(", "))}</p>`:""}
        <div id="actions">
          <div class="row"><strong>${t("All ports","所有端口")} · v${p.version}</strong>
            ${button("undo","undo",t("Restore previous","恢复上一版"),"quiet",!permit("undo"))}</div>
          <p class="small">${t("Saving updates this port’s draft. Publishing loads the saved version for all ports on this gateway.",
            "保存只更新当前端口草案。发布会加载本台网关所有端口的已保存配置。")}</p>
          ${button("publish","publish",p.appliedVersion===p.version?t("Version loaded","当前版本已加载"):t("Review and publish","核对并发布"),"secondary publish",!permit("publish"))}
          ${!availableExits(p)?`<p class="pending">${t("A saved exit is no longer assigned. Review each port.","已保存的出口存在未绑定项，请逐端口核对。")}</p>`:""}
        </div>
      </div>
    </aside>`;
  }

  const extraHosts=()=>new Set(plan().extensions.flatMap(s=>s.domains));
  const custom=()=>{
    const grouped=extraHosts();
    return current().domains.filter(host=>!grouped.has(host));
  };
  const coverage=s=>s.domains.filter(host=>current().domains.includes(host)).length;
  function rules(){
    const p=plan(),d=current(),r=record();
    const tabs=[
      ["services",t("Services","服务"),d.services.length+" / "+p.catalog.length],
      ["extensions",t("Groups","扩展组"),p.extensions.filter(s=>coverage(s)).length+" / "+p.extensions.length],
      ["custom",t("Custom","自定义"),custom().length]
    ];
    return `<section id="rules" class="card">
      <div class="row"><h2>${t("Local exceptions","本地直连例外")}</h2>
        <span class="small" id="host-count">${hostSet(p,d).size} ${t("unique hosts","个独立主机")}</span></div>
      <p class="small">${t("Selected hosts use the local connection for all apps on this port. Other destinations keep the default exit.",
        "选中的主机对该端口的所有应用走本地直连，其余目标保留默认出口。")}</p>
      <div class="tabs" role="group" aria-label="${t("Rules","规则")}">${tabs.map(([tab,label,n])=>
        `<button type="button" data-act="tab" data-tab="${tab}" aria-pressed="${r.tab===tab}">${label}<small>${n}</small></button>`).join("")}</div>
      ${r.tab==="custom"?`<form id="new-host" autocomplete="off">
        <div class="add"><input id="host" maxlength="255" value="${h(currentEdit()?.input||"")}" placeholder="portal.example.org"
          aria-label="${t("Exact hostname","完整域名")}" spellcheck="false" autocapitalize="none" autocorrect="off"${writable()?"":" disabled"}>
          ${button("add","add",t("Add","添加"),"secondary",!writable())}</div>
        <p class="small">${t("Exact hostnames only. Custom and grouped hosts share 128 slots.","仅限完整域名，自定义和扩展组共用 128 个名额。")} ${d.domains.length} / 128</p></form>`:
        `<input id="search" type="search" autocomplete="off" value="${h(r.search)}" placeholder="${t("Search names or hosts","搜索名称或域名")}"
          aria-label="${t("Search rules","搜索规则")}" autocapitalize="none" spellcheck="false">
        ${r.tab==="extensions"?`<p class="small">${t("Open a group to select individual hosts. Shared names change in every group.","展开分组可逐项勾选。同名主机在所有分组中同步改变。")}</p>`:""}`}
      <p role="alert" id="error" hidden></p>
      <div id="items"></div>
      <div id="pager" class="row bottom"></div>
    </section>`;
  }
  function entries(){
    const r=record(),isCustom=r.tab==="custom",isGroup=r.tab==="extensions";
    const q=r.search.trim().toLowerCase();
    const rows=isCustom?custom():(isGroup?plan().extensions:plan().catalog)
      .filter(s=>[s.name,s.id,...s.domains].join(" ").toLowerCase().includes(q));
    const pages=Math.max(1,Math.ceil(rows.length/perPage));
    r.page=Math.max(0,Math.min(r.page,pages-1));
    const skip=r.page*perPage;
    el("items").innerHTML=rows.slice(skip,skip+perPage).map(s=>{
      const disabled=writable()?"":" disabled";
      if(isCustom)return `<div class="host-row"><span class="host">${h(s)}</span>
        <button class="quiet" type="button" data-act="remove" data-host="${h(s)}"${disabled}>${t("Remove","移除")}</button></div>`;
      const n=isGroup?coverage(s):current().services.includes(s.id)?s.domains.length:0;
      const checked=n===0?"false":n===s.domains.length?"true":"mixed";
      return `<div class="item">
        <details class="group" data-id="${h(s.id)}">
          <summary>${h(s.name)}<small>${n} / ${s.domains.length} ${t("hosts","个主机")}${checked==="mixed"?t(" · Partial"," · 部分"):""}</small></summary>
          ${s.domains.map(host=>isGroup?`<label class="host"><input type="checkbox" data-host="${h(host)}"${current().domains.includes(host)?" checked":""}${disabled}>${h(host)}</label>`:
            `<span class="host">${h(host)}</span>`).join("")}
        </details>
        <button type="button" role="checkbox" class="toggle" aria-checked="${checked}" aria-label="${h(s.name)}"
          data-act="toggle" data-id="${h(s.id)}"${disabled}><span></span></button>
      </div>`;
    }).join("") || `<p class="empty">${isCustom?t("No additional hosts","暂无其他域名"):t("No matching rules","未找到规则")}</p>`;
    el("pager").innerHTML=`<span>${rows.length} ${t("items","项")}</span>${pages>1?`<div class="buttons">
      ${button("prev","prev",t("Previous","上一页"),"",r.page===0)}
      <span>${r.page+1} / ${pages}</span>
      ${button("next","next",t("Next","下一页"),"",r.page===pages-1)}</div>`:""}`;
  }

  function render(){
    document.documentElement.lang=chinese?"zh-CN":"en";
    el("title").textContent=t("LAN gateways","局域网管理");
    document.title=el("title").textContent+" · Pathloom";
    el("back").textContent=t("Server","服务器");
    el("language").textContent=t("中文","English");
    el("refresh").textContent=t("Refresh","刷新");
    announce();
    const box=el("workspace");
    if(!authorized()){box.replaceChildren();return}
    if(!sites.length){
      box.innerHTML=error?"":`<p class="card">${t("No gateways are paired yet.","尚未绑定网关。")}</p>`;
      return;
    }
    const show=selectedSite() && plan();
    box.innerHTML=gateway()+(show?`${removedPorts()}<div class="columns">${side()}${rules()}</div>`:"")+`<p class="small">${footerNotice()}</p>`;
    if(show)entries();
  }

  function openConfirm(action,missing=""){
    const local=action==="discard"||action==="keep";
    if(!local && !permit(action))return;
    const p=plan(),s=selectedSite(),row=currentPort();
    pending={action,site,port:row.port,missing,version:p.version};
    const prompt={
      discard:[t("Discard this port’s edits?","放弃本端口的编辑？"),t("The editor will return to the saved version. Your other edits stay in place.",
        "当前端口将恢复到已保存的版本，其他端口的编辑会保留。"),t("Discard edits","放弃修改")],
      keep:[t("Keep this port’s local edits?","保留本端口的本地修改？"),t("Your next save would replace the newer settings on the gateway. Review the changes first. This step does not save.",
        "下次保存将替换网关上的新版配置，请先核对差异。此步骤不会写入。"),t("Keep local edits","保留本地修改")],
      publish:[t("Publish all ports?","发布所有端口？"),t("Load this saved version on the selected gateway. New connections on active ports may use a different exit. Cabling and client settings stay unchanged.",
        "将此已保存版本加载到选定网关。已接管端口的新连接可能使用不同出口，接线和客户端设置维持不变。"),t("Publish","确认发布")],
      undo:[t("Restore the previous draft?","恢复上一版草案？"),t("The previous settings for every port on this gateway will become a new saved draft. Review it before publishing. Traffic stays on the loaded version.",
        "将本台网关所有端口的上一版设置保存为新草案。请核对后再发布。实际流量仍使用已加载版本。"),t("Restore draft","确认恢复")]
    }[action];
    const dialog=el("confirm");
    dialog.innerHTML=`<h2 id="dialog-title">${prompt[0]}</h2>
      <p><strong>${local?portName(s,missing||row.port):h(s.name)} · v${p.version}</strong></p>
      <p>${missing?t("The local copy for this missing port will be removed. No changes will be sent to the gateway.",
        "将移除该缺失端口的本地副本，不会向网关发送变更。"):prompt[1]}</p>
      ${action==="publish"?p.ports.map(port=>`<div class="summary"><div class="row">
        <strong>${h(portLabel(port.port))} · ${h(exitName(port.exit))}</strong>
        <span class="small">${status(port)}</span>
        </div><small>${hostSet(p,port).size} ${t("local exceptions","个本地直连主机")}</small></div>`).join(""):""}
      ${action==="keep"?`<ul>${diff(row,current()).map(line=>`<li>${h(line)}</li>`).join("")}</ul>`:""}
      <div class="buttons">${button("cancel","cancel",t("Cancel","取消"))}
        ${button("confirm-action","confirm",prompt[2],"primary")}</div>`;
    dialog.showModal();
    el("cancel").focus({preventScroll:true});
  }

  function confirm(){
    const p=pending;
    if(!p || !el("confirm").open)return;
    pending=null;
    el("confirm").close();
    if(site!==p.site || record().port!==p.port || plan().version!==p.version)return;
    if(p.action==="discard"){
      record().edits.delete(p.missing||p.port);message="";render();
    } else if(p.action==="keep"){
      if(!writable() || !currentEdit()?.conflict)return;
      currentEdit().base=copyDevice(currentPort());
      currentEdit().conflict=false;
      message="kept";render();
    } else write(p.action);
  }

  function getEdit(){
    const row=currentPort();
    if(!currentEdit())record().edits.set(row.port,{base:copyDevice(row),device:copyDevice(row),input:"",conflict:false});
    return currentEdit();
  }
  function warn(text){
    el("error").textContent=text;
    el("error").hidden=false;
  }
  function exactName(input){
    if(!input || /[\s:/\\*%?#@[\]]/.test(input))return "";
    try{
      const host=new URL("https://"+input).hostname.toLowerCase().replace(/\.$/,"");
      const parts=host.split(".");
      if(host.length>253 || parts.length<2 || !parts.every(s=>/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(s)) ||
        !/^[a-z][a-z0-9-]+$/.test(parts.at(-1)) || /(?:^|\.)(?:local|internal|lan|localhost|example|invalid|test|onion|localdomain|arpa)$/.test(host))return "";
      return host;
    }catch{return ""}
  }
  function changeNames(hosts,add){
    const names=new Set(current().domains);
    for(const host of hosts)if(add)names.add(host);else names.delete(host);
    if(names.size>128){
      warn(t("This would exceed 128 custom and grouped hosts. No names changed.","自定义与扩展组域名将超过 128 个，本次未做修改。"));
      return false;
    }
    getEdit().device.domains=[...names].sort();
    return true;
  }
  function edited(){
    message="";
    const open=new Set([...document.querySelectorAll("details.group[open]")].map(e=>e.dataset.id));
    render();
    for(const group of document.querySelectorAll("details.group"))if(open.has(group.dataset.id))group.open=true;
  }
  function addHost(){
    if(!writable())return;
    const name=exactName(el("host").value);
    if(!name)return warn(t("Use an exact public hostname without a path, IP or wildcard.","请填写精确公网域名，不可含路径、IP 或通配符。"));
    if(current().domains.includes(name)||plan().catalog.some(s=>s.domains.includes(name)))
      return warn(t("Already listed here or in Services.","此域名已列出，或属于基础服务。"));
    if(!changeNames([name],true))return;
    getEdit().input="";
    if(extraHosts().has(name)){record().tab="extensions";record().search=name;record().page=0}
    else record().page=Math.floor(custom().indexOf(name)/perPage);
    edited();
    el("host")?.focus({preventScroll:true});
  }

  document.addEventListener("click",event=>{
    const target=event.target.closest("button[data-act]");
    if(!target || target.disabled || busy)return;
    const {act,port,tab,id,host}=target.dataset;
    if(act==="refresh"){read();return}
    if(act==="language"){chinese=!chinese;render();return}
    if(!authorized() || !plan())return;
    const r=record();
    switch(act){
      case "port":
        if(!plan().ports.some(p=>p.port===port))return;
        r.port=port;r.page=0;r.search="";message="";render();break;
      case "tab":
        r.tab=tab;r.page=0;r.search="";render();break;
      case "prev":case "next":
        r.page+=act==="prev"?-1:1;entries();break;
      case "save":write("save");break;
      case "discard-missing":openConfirm("discard",port);break;
      case "undo":case "publish":case "discard":case "keep":openConfirm(act);break;
      case "confirm":confirm();break;
      case "cancel":pending=null;el("confirm").close();break;
      case "add":addHost();break;
      case "remove":
        if(writable()&&changeNames([host],false))edited();
        break;
      case "toggle":{
        if(!writable())return;
        if(r.tab==="services"){
          const d=getEdit().device;
          d.services=d.services.includes(id)?d.services.filter(x=>x!==id):[...d.services,id].sort();
        }else{
          const s=plan().extensions.find(x=>x.id===id);
          if(!s||!changeNames(s.domains,coverage(s)<s.domains.length))return;
        }
        edited();
        [...document.querySelectorAll(".toggle")].find(e=>e.dataset.id===id)?.focus({preventScroll:true});
        break;
      }
    }
  });

  document.addEventListener("input",event=>{
    const input=event.target;
    if(busy || !writable() && input.id!=="search")return;
    if(input.id==="search"){record().search=input.value;record().page=0;entries()}
    if(input.id==="host"){
      getEdit().input=input.value;
      el("error").hidden=true;
      const prior=el("changes").open;
      document.querySelector(".side").outerHTML=side();
      el("changes").open=prior;
    }
  });
  document.addEventListener("submit",event=>{
    event.preventDefault();
    if(!busy && event.target.id==="new-host")addHost();
  });
  document.addEventListener("change",event=>{
    const input=event.target;
    if(busy)return;
    if(input.id==="site"){read(input.value);return}
    if(!writable())return;
    if(input.id==="exit"&&currentPort().exits.includes(input.value)){
      getEdit().device.exit=input.value;edited();el("exit").focus({preventScroll:true});
    }else if(input.matches("input[data-host]")){
      if(!changeNames([input.dataset.host],input.checked)){input.checked=!input.checked;return}
      const host=input.dataset.host;
      edited();
      [...document.querySelectorAll("input[data-host]")].find(e=>e.dataset.host===host)?.focus({preventScroll:true});
    }
  });
  el("confirm").addEventListener("cancel",()=>{pending=null});
  window.addEventListener("beforeunload",event=>{
    if(unsaved()||busy){event.preventDefault();event.returnValue=""}
  });
  read();
})();
