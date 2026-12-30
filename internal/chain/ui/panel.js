"use strict";

// The browser keeps a draft in memory. Only an explicit save changes the
// service. Authentication cookies cannot be read by this script.
const $ = id => document.getElementById(id);
const all = sel => [...document.querySelectorAll(sel)];
const html = value => String(value ?? "").replace(/[&<>"']/g, c => ({
  "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
})[c]);
const icons = {
  route: "M4 4h5v5H4zM15 15h5v5h-5zM15 4h5v5h-5zM9 6.5h6M6.5 9v6a2.5 2.5 0 0 0 2.5 2.5h6",
  shield: "M12 3l8 3v6c0 4.7-4 7.8-8 9-4-1.2-8-4.3-8-9V6l8-3zM8 12l2.6 2.6L16 9",
  key: "M14.5 14.5a6 6 0 1 0-5-5L3 16v5h5v-3h3v-3zM16 8h.01",
  history: "M3 11a9 9 0 1 1 2 7M3 4v7h6M12 7v5l3 2",
  test: "M3 5h18v14H3zM7 10l2 2-2 2M12 14h5",
  refresh: "M4 10a8.2 8.2 0 0 1 14.1-3.8L21 9M21 4v5h-5M20 14a8.2 8.2 0 0 1-14.1 3.8L3 15M3 20v-5h5",
  exit: "M9 4H4v16h5M13 7l5 5-5 5M8 12h11",
  check: "M5 12l4.2 4.2L19 6.5",
  plus: "M12 5v14M5 12h14",
  import: "M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5",
  edit: "M4 20l4.5-1L20 7.5 16.5 4 5 15.5zM14 6.5l3.5 3.5",
  up: "M5 15l7-7 7 7",
  down: "M5 9l7 7 7-7",
  close: "M6 6l12 12M18 6L6 18",
  lock: "M6 10h12a1 1 0 0 1 1 1v8a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-8a1 1 0 0 1 1-1zM8 10V7a4 4 0 0 1 8 0v3M12 14v2",
  info: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M12 11v5M12 7.5v.2",
  direct: "M5 17 18 4M8 4h10v10M5 8v12h12",
  deny: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M6 6l12 12",
  server: "M4 4h16v6H4zM4 14h16v6H4zM7 7h.2M7 17h.2M11 7h5M11 17h5",
  upstream: "M3 12h12m-4-4 4 4-4 4M6 8V5a2 2 0 0 1 2-2h11a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2v-3",
  send: "M12 20V4m-6 6 6-6 6 6",
  receive: "M12 4v16m-6-6 6 6 6-6",
  globe: "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M3 12h18M12 3c-5 5-5 13 0 18M12 3c5 5 5 13 0 18",
  layers: "M12 3l9 5-9 5-9-5zM3 12l9 5 9-5M3 16l9 5 9-5",
  duplicate: "M8 8h12v12H8zM15 4H4v11",
  undo: "M9 5 3 11l6 6M3 11h11a6 6 0 0 1 6 6",
  plug: "M8 3v5M16 3v5M5 8h14v3a7 7 0 0 1-14 0zM12 18v3",
  timer: "M20 14a8 8 0 1 1-16 0 8 8 0 0 1 16 0M10 2h4M12 10v4l3 2"
};
const icon = name => `<svg class="icon" aria-hidden="true" viewBox="0 0 24 24"><path d="${icons[name] || icons.info}"/></svg>`;
const tag = (text, tone="") => `<span class="tag ${tone}">${html(text)}</span>`;
const button = (id,text,symbol,style="") => `<button type="button" id="${id}" class="${style}">${symbol ? icon(symbol):""}${html(text)}</button>`;
const time = seconds => seconds ? new Date(seconds * 1000).toLocaleString("zh-CN", {hour12:false}) : "—";
const bytes = n => n < 1024 ? n+" B" : n < 1048576 ? (n/1024).toFixed(1)+" KiB" : (n/1048576).toFixed(2)+" MiB";
const empty = (symbol,title,description) => `<div class="empty"><div class="node-icon">${icon(symbol)}</div><h3>${html(title)}</h3><p>${html(description)}</p></div>`;
const kpi = (label,value,sub) => `<section class="card kpi"><span class="caption">${html(label)}</span><strong>${html(value)}</strong><small>${html(sub)}</small></section>`;
const keyFor = target => target.site+"/"+target.port;
const targetOf = key => ({site:key.split("/")[0],port:Number(key.split("/")[1])});
const isSite = () => state.role==="site";
const siteOf = target => state.sites.find(s=>s.id===target.site);
const slotName = target => siteOf(target).label+" · P"+target.port;
const availableTargets = () => state.sites.flatMap(s=>s.enabled.map(port=>({site:s.id,port})));
const currentLinks = () => state.bindings.filter(b=>keyFor(b.target)===keyFor(selected));
const options = (items,active) => items.map(o=>`<option value="${html(o.id)}" ${active===o.id?"selected":""}>${html(o.label)}</option>`).join("");
const targetOptions = () => options(availableTargets().map(t=>({id:keyFor(t),label:slotName(t)})),keyFor(selected));
let state=null, page="routes", selected=null, draft=null, focusRow=-1, toastTimeout=0;
let livePoll=false,liveUntil=0,remoteVersion=0;
let gatewayUntil=0,gatewayObserved=0,gatewayTimer=0,upstreamJob=null;
const upstreamResults=new Map();
let showFilter="all", resize=null, frame=0, serverStart=0;
let pageInfo=null, modalHandler=null, transferClock=0, transferLimit=0;
function clearTransfer(){
  clearTimeout(transferClock);transferClock=0;transferLimit=0;
  const node=$("mobile-transfer");
  if(node){
    node.textContent="单次地址已从本窗口移除。已下载的配置仍需单独撤销。";
    node.className="quiet";node.removeAttribute("id");
  }
}
function guardTransfer(){
  if(!transferLimit)return;
  if(!state||!$("mobile-transfer")||Date.now()>=transferLimit){clearTransfer();return}
  clearTimeout(transferClock);
  transferClock=setTimeout(guardTransfer,Math.max(1,transferLimit-Date.now()));
}
window.addEventListener("pagehide",clearTransfer);
document.addEventListener("visibilitychange",guardTransfer);
const now = () => state.now+Math.floor((performance.now()-serverStart)/1000);
const authorized = g => g.activated>0 && g.revoked===0 && g.expires>now() && g.used<g.limit;
const dirty = () => !!state && !!draft && JSON.stringify(draft)!==JSON.stringify(state.plans[keyFor(selected)]);

function toast(message,bad=false) {
  clearTimeout(toastTimeout);
  $("toast").textContent=message;
  $("toast").className=bad?"error":"";
  $("toast").hidden=false;
  toastTimeout=setTimeout(()=>$("toast").hidden=true,bad?6500:3100);
}
function busy(button,action) {
  if (button.disabled) return;
  button.disabled=true;
  return Promise.resolve().then(action).catch(e=>toast(e.message,true)).finally(()=>{
    if(button.isConnected) button.disabled=false;
    if(page==="routes" && $("save-plan")) $("save-plan").disabled=!dirty();
  });
}
async function api(path,body) {
  const req={method:body===undefined?"GET":"POST",cache:"no-store",credentials:"same-origin",mode:"same-origin",referrerPolicy:"same-origin",redirect:"error",headers:{}};
  if(body!==undefined) {
    req.headers["Content-Type"]="application/json";
    if(state) req.headers["X-CSRF-Token"]=state.csrf;
    req.body=JSON.stringify(body);
  }
  let result,res;
  try {
    res=await fetch("/api/"+path,{...req,signal:AbortSignal.timeout(21000)});
    result=await res.json();
  } catch { throw new Error("未收到完整响应，请先刷新确认状态。系统不会自动重试。"); }
  if(!res.ok) {
    if(res.status===401 && (path==="state" || result.error?.startsWith("请重新登录"))) showLogin();
    throw new Error(result.error||"未能完成操作");
  }
  return result;
}
function showLogin() {
  if($("modal").open) $("modal").close();
  if(resize) resize.disconnect();
  state=null; draft=null; selected=null;page="routes";
  gatewayUntil=0;gatewayObserved=0;liveUntil=0;upstreamResults.clear();
  clearTimeout(gatewayTimer);
  $("gateway-card").hidden=true;$("gateway-card").replaceChildren();
  delete $("gateway-card").dataset.status;
  $("workspace").hidden=true;
  $("view").replaceChildren();$("navigation").replaceChildren();
  $("instance").textContent="";$("overline").textContent="";$("access-scope").textContent="";
  $("login").reset();$("login-error").textContent="";
  const otp=pageInfo?.requireOTP===true;
  $("login-factor").hidden=!otp;$("login-otp").required=otp;
  $("login-title").textContent=pageInfo?.role==="hub"?"服务器控制台":"局域网控制台";
  $("login-hint").textContent=otp?"使用管理密钥和验证器登录。":"使用这台控制器的管理密钥登录。";
  $("loading").hidden=true;$("signin").hidden=false;
}
async function refresh() {
  const started=Date.now();
  const latest=await api("state");
  serverStart=performance.now();
  state=latest;
  upstreamResults.clear();
  acceptSnapshot(latest,started);
  if(!selected||!state.plans[keyFor(selected)]) selected=availableTargets()[0];
  draft=structuredClone(state.plans[keyFor(selected)]);
  focusRow=draft.rules.length ? 0:-1;
  $("loading").hidden=true;$("signin").hidden=true;$("workspace").hidden=false;
  render();
}
function dialog(title,body,label,handler,{danger=false,extra=""}={}) {
  clearTransfer();
  $("dialog-title").textContent=title;$("dialog-body").innerHTML=body;
  $("dialog-error").textContent="";
  $("dialog-actions").innerHTML=extra+button("cancel-dialog","取消","","flat")+
    `<button type="submit" class="primary ${danger?"danger":""}">${html(label)}</button>`;
  $("cancel-dialog").onclick=()=>$("modal").close();
  modalHandler=handler;
  if(!$("modal").open) $("modal").showModal();
}
function confirmAction(title,body,buttonText,handler,danger=false) {
  dialog(title,`<p>${html(body)}</p>`,buttonText,handler,{danger});
}
function requestTransition(next,restore) {
  if(!dirty()){next();return}
  if(restore)restore();
  confirmAction("放弃未保存的修改？","离开当前策略会丢弃草稿，已保存的版本保持不变。","放弃草稿",async()=>{draft=structuredClone(state.plans[keyFor(selected)]);await next()},true);
}
// Only the hub's public catalogue can supply exit choices. No endpoint or
// credential is accepted here, and the name list never enlarges an entitlement.
function upstreams() {
  if(state?.role!=="hub"||!Array.isArray(state.upstreams))return [];
  return state.upstreams.filter(u=>u&&typeof u.id==="string"&&u.id&&
    !["direct","deny"].includes(u.id)&&Array.isArray(u.domains));
}
const upstreamFor=id=>upstreams().find(u=>u.id===id);
const upstreamLabel=u=>u.label||u.id;
const displayExit=u=>upstreams().some(v=>v.id!==u.id&&upstreamLabel(v)===upstreamLabel(u))?upstreamLabel(u)+" · "+u.id:upstreamLabel(u);
const providerName=u=>u.provider==="webshare"?"Webshare":u.provider==="proxy-seller"?"Proxy-Seller":"通用代理";
const transportName=u=>u.transport==="ip"?"IP 认证":u.transport==="tls"?"TLS 连接":"传输待核对";
const exitEnabled=u=>u?.enabled===true&&u.configured!==false&&u.needsReview!==true;
const exitState=u=>u.configured===false?"地址未就绪":u.needsReview===true?"登记待复核":exitEnabled(u)?"已启用":"已停用";
function pathFor(domain,target) {
  const plan=state.plans[keyFor(target)];
  return plan.rules.find(r=>domain===r.value||(r.kind==="DOMAIN-SUFFIX"&&domain.endsWith("."+r.value)))?.action||plan.default;
}
function exitRestriction(u,domain){
  if(!exitEnabled(u))return "出口"+exitState(u);
  if(!u.domains.includes(domain))return "不在出口范围内";
  return "";
}
function routeLabel(domain,target){
  const action=pathFor(domain,target),u=upstreamFor(action);
  const reason=u?exitRestriction(u,domain):"";
  const label=u?displayExit(u):actionName(action);
  return tag(label+(reason?" · "+reason:""),reason||action==="deny"?"review":"accent");
}
function scopeNote(){
  return upstreams().length?'<p class="scope-note">授权不能扩大出口范围。出口停用或域名超出范围时，请求会停止。</p>':"";
}
function scopeChoice(name,field,checked,pins=false){
  const marked=(pins||upstreams().length)&&state.web?.domains.includes(name);
  const label=field==="web-host"?`<code>${html(name)}</code>`:html(name);
  return `<label class="check"><input type="checkbox" name="${field}" value="${html(name)}" ${checked?"checked":""}>
    <span class="choice-detail">${label}${marked?`<small data-route-for="${html(name)}"></small>`:""}</span></label>`;
}
function bindScope(id){
  const items=all("#dialog-body [data-route-for]");
  if(!items.length)return;
  const field=$(id);
  const update=()=>{
    const t=targetOf(field.value);
    for(const row of items)row.innerHTML="端口策略"+routeLabel(row.dataset.routeFor,t);
  };
  field.addEventListener("change",update);
  update();
}
function grantExits(g){
  if(!upstreams().length||!state.web)return "";
  const names=g.domains.filter(d=>state.web.domains.includes(d)&&upstreamFor(pathFor(d,g.target)));
  if(!names.length)return "";
  return `<div class="grant-exits">${names.map(d=>`<span><code>${html(d)}</code> → ${routeLabel(d,g.target)}</span>`).join("")}</div>`;
}
// A saved pin is an explicit choice. Keep even an unavailable choice visible
// until the operator changes it or removes the domain from this grant.
const savedPin=(item,d)=>state.role==="hub"&&item?.pins&&Object.hasOwn(item.pins,d)?item.pins[d]:"";
function pinReason(id,d){
  if(!id||id==="direct")return "";
  const u=upstreamFor(id);
  return u?exitRestriction(u,d):"原出口未登记";
}
function clientTarget(c,d){
  const pin=savedPin(c,d);
  if(!pin){
    if(!upstreams().length||!upstreamFor(pathFor(d,c.target)))return tag(d);
    return `<span class="client-path"><code>${html(d)}</code> · 端口策略 ${routeLabel(d,c.target)}</span>`;
  }
  const u=upstreamFor(pin);
  const label=pin==="direct"?"服务器直连":u?displayExit(u):pin;
  const issue=pinReason(pin,d),denied=pathFor(d,c.target)==="deny";
  return tag([d,"固定至 "+label,issue,denied?"端口拒绝优先":""].filter(Boolean).join(" · "),issue||denied?"review":"accent");
}
function pinChoice(d,item){
  const current=savedPin(item,d),selected=item?.domains.includes(d);
  const choices=[{id:"",label:"按端口策略"},{id:"direct",label:"固定 · 服务器直连"}];
  for(const u of upstreams()){
    if(!exitRestriction(u,d))choices.push({id:u.id,label:"固定 · "+upstreamLabel(u)+" · "+u.id});
  }
  const held=pinReason(current,d);
  const retained=held?`<option value="${html(current)}" selected disabled>保留固定 · ${html(upstreamFor(current)?.label||current)} · ${html(held)}</option>`:"";
  return `<div class="pin-row">${scopeChoice(d,"web-host",selected,true)}
    <div class="pin-field" ${selected?"":"hidden"}>
      <select aria-label="固定出口 · ${html(d)}" data-pin-domain="${html(d)}" ${selected?"":"disabled"}>${options(choices,current)}${retained}</select>
      <small class="pin-note" role="status"></small>
    </div></div>`;
}
function bindPins(){
  const position=$("web-position");
  for(const row of all("#dialog-body .pin-row")){
    const check=row.querySelector("input"),field=row.querySelector(".pin-field");
    const select=row.querySelector("select"),note=row.querySelector(".pin-note");
    const update=()=>{
      field.hidden=!check.checked;select.disabled=!check.checked;
      const id=select.value,d=check.value;
      const denied=pathFor(d,targetOf(position.value))==="deny";
      const held=pinReason(id,d);
      const risk=upstreamFor(id)?.transport==="ip";
      note.textContent=(denied?"端口拒绝优先，请求将停止。":"")+
        (held?"原固定出口不可用。保留该选择时，请求会停止。":"")+
        (risk?"IP 认证的代理段可见目标 IP 和端口。":"");
      note.hidden=!note.textContent;
    };
    check.onchange=update;select.onchange=update;
    position.addEventListener("change",update);update();
  }
}
function clientPins(item,domains){
  const entries=[];
  if(Object.keys(item?.pins||{}).some(d=>!state.web.domains.includes(d))){
    throw Error("原固定域名已不在登记范围内。请先复核应用授权。");
  }
  const fields=all("#dialog-body [data-pin-domain]");
  for(const d of domains){
    const field=fields.find(f=>f.dataset.pinDomain===d);
    if(!field||field.disabled||field.selectedIndex<0)throw Error("请核对勾选域名的出口。");
    const id=field.value;
    if(!id)continue;
    if(pinReason(id,d)&&id!==savedPin(item,d))throw Error("所选出口不适用于这个域名，请重新核对。");
    entries.push([d,id]);
  }
  return Object.fromEntries(entries);
}
function usedExits(plan){
  const used=new Set([plan.default,...plan.rules.map(r=>r.action)]);
  return upstreams().filter(u=>used.has(u.id));
}
function exitRuleHint(u){
  if(!u)return "";
  const risk=u.transport==="ip"?" IP 认证下，代理段可见目标 IP 和端口。":"";
  return (exitEnabled(u)?"此出口只允许 "+u.domains.length+" 个已登记的完整域名。":"出口"+exitState(u)+"，匹配的请求将停止。")+risk;
}
function previewDetail(p){
  const action=p.match.action,u=upstreamFor(action);
  if(action==="deny")return "请求会被阻止";
  if(u){
    const restriction=exitRestriction(u,p.name);
    if(restriction)return restriction+"，请求将停止";
    if(!p.registered||!p.web)return "未确认该 HTTPS 目标的登记或授权，请求将停止";
    return providerName(u)+" · "+transportName(u)+" · 在出口范围内，仍需核对授权、额度与实际连接";
  }
  if(p.web)return p.registered?"登记的 HTTPS 目标，仍需应用授权与接入状态通过核对":"没有可用授权或未登记的 HTTPS 目标";
  return p.registered?"服务已登记，实际使用时仍会检查授权与可用性":"缺少可用的服务登记或授权，实际请求将停止";
}
function actions() {
  const groups=new Set(state.catalog.map(o=>o.group));
  const a=[{id:"direct",label:state.web?(isSite()?"本地直连":"服务器直连"):(isSite()?"本机服务":"服务器本机"),icon:"direct",note:state.web?"指定站点或本机服务":"仅限登记的本地服务"}];
  for(const p of state.peers) {
    const link=currentLinks().find(l=>l.server===p.id);
    const usable=link&&!link.suspended&&authorized(link.info);
    a.push({...p,icon:"server",note:!link?"尚未绑定":usable?"已绑定 · "+link.info.domains.length+" 项服务":"授权待复核"});
  }
  for(const u of upstreams()){
    const note=exitEnabled(u)?providerName(u)+" · "+u.domains.length+" 个域名":exitState(u)+" · 请求将停止";
    a.push({id:u.id,label:displayExit(u),icon:"upstream",note,upstream:true,off:!exitEnabled(u)});
  }
  for(const group of groups) if(group!=="direct"&&!a.some(item=>item.id===group)) a.push({id:group,label:group,icon:"layers",note:"登记的服务组"});
  a.push({id:"deny",label:"阻止",icon:"deny",note:"终止请求，不切换目标"});
  return a;
}
const actionName=id=>actions().find(a=>a.id===id)?.label||"未知动作";
function versionNotice(){
  return state&&remoteVersion!==state.version?'<p class="note warning">配置已在其他会话更新。请刷新后再操作。</p>':"";
}
function probeSummary(u){
  if(upstreamJob?.check===u.id)return tag("正在核验","accent")+"<small>等待自有 HTTPS 服务响应…</small>";
  const record=upstreamResults.get(u.id);
  const checked=record?record.checked:u.checked;
  const dated=stampValid(checked)&&checked<=now()+1;
  let result=record?.result||(dated?(u.healthy===true?"ok":u.healthy===false?"failed":"unverified"):checked===0?"none":"unverified");
  if(result==="ok"&&(!dated||u.needsReview===true||u.configured===false))result="unverified";
  const label=({ok:"上次核验成功",offline:"未能连接",refused:"请求被拒绝",unverified:"结果未核实",
    disabled:"出口已停用",failed:"上次未通过",none:"尚未核验",lost:"未收到结果"})[result];
  const tone=result==="ok"?"ok":result==="none"?"":"review";
  const latency=dated&&record&&Number.isFinite(record.ms)&&record.ms>=0
    ?" · "+record.ms.toLocaleString("zh-CN",{maximumFractionDigits:1})+" ms":"";
  const stamp=dated?time(checked)+latency:result==="lost"?"请刷新确认，未自动重试。":"";
  return tag(label,tone)+(stamp?`<small>${html(stamp)}</small>`:"");
}
function syncExitControls(){
  if(!state||page!=="upstreams")return;
  for(const b of all("[data-check-upstream],[data-toggle-upstream]")){
    const id=b.dataset.checkUpstream??b.dataset.toggleUpstream;
    const u=upstreamFor(id);
    b.disabled=!!upstreamJob||!u||remoteVersion!==state.version||
      (b.hasAttribute("data-check-upstream")?!exitEnabled(u):u.configured===false&&!u.enabled);
  }
}
function paintProbe(u){
  if(page!=="upstreams"||!state)return;
  const output=$("probe-"+u.id);
  if(output)output.innerHTML=probeSummary(u);
}
async function checkUpstream(u){
  if(upstreamJob||!exitEnabled(u)||remoteVersion!==state.version)return;
  const origin=state;
  upstreamJob={check:u.id};
  syncExitControls();paintProbe(u);
  try{
    const data=await api("upstream/check",{id:u.id});
    if(origin!==state)return;
    const acceptable=["ok","offline","refused","unverified","disabled"].includes(data.result);
    const result=acceptable&&(data.result!=="ok"||data.ok===true)?data.result:"unverified";
    upstreamResults.set(u.id,{result,checked:data.checked,ms:data.latencyMs});
  }catch{
    if(origin===state)upstreamResults.set(u.id,{result:"lost"});
  }finally{
    upstreamJob=null;
    const current=upstreamFor(u.id);
    if(current)paintProbe(current);
    syncExitControls();
  }
}
function toggleUpstream(u){
  if(upstreamJob||!u||remoteVersion!==state.version||u.configured===false&&!u.enabled)return;
  const origin=state,version=state.version,enabled=!u.enabled;
  const label=enabled?"启用":"停用";
  const review=enabled&&u.needsReview===true?"原确认与当前登记不符。请先核对受信任的部署记录。":"";
  const risk=enabled&&u.transport==="ip"?" IP 认证的代理段可见目标 IP 和端口。":"";
  const explain=enabled?"启用后，已保存的规则可使用该出口。只有同时满足出口范围、端口策略和授权的请求才可连接。":
    "相关规则和固定选择仍会保留。使用此出口的请求将停止，不会切换到直连或其他出口。";
  confirmAction(label+"“"+displayExit(u)+"”？",review+explain+risk+" 其他出口和授权范围保持不变。","确认"+label,async()=>{
    if(upstreamJob||origin!==state||version!==remoteVersion)throw Error("状态已变化，请刷新确认。");
    upstreamJob={toggle:u.id};
    syncExitControls();
    try{
      const result=await api("upstream/enable",{id:u.id,version,enabled});
      if(origin!==state)return;
      if(result?.ok===false)throw Error();
      await refresh();
      if(upstreamFor(u.id)?.enabled!==enabled)throw Error();
      toast("出口已"+label);
    }catch{
      if(state)throw Error("变更结果未核实。请关闭对话框并刷新确认，系统不会自动重试。");
    }finally{
      upstreamJob=null;
      syncExitControls();
    }
  },!enabled);
}
function upstreamCard(u){
  const title=upstreamLabel(u),on=exitEnabled(u);
  const note=u.transport==="ip"?"IP 认证不会加密代理握手。服务器到代理这一段可见目标 IP 和端口等连接元数据。":
    u.transport==="tls"?"代理连接使用 TLS，目标站点的 HTTPS 证书仍需单独验证。":"未核实代理连接的传输方式。";
  const review=u.configured===false?"请先在受信任的部署配置中完成出口登记。":
    u.needsReview===true?"登记信息与原确认不符。请核对服务商、地址、传输方式和域名范围，再决定是否启用。":"";
  return `<section class="card exit-card" data-upstream="${html(u.id)}">
   <div class="exit-top">
    <div class="exit-name">
     <span class="node-icon">${icon("upstream")}</span>
     <div><div class="inline"><h2>${html(title)}</h2>${tag(exitState(u),on?"accent":review?"review":"")}</div>
     <p>${providerName(u)} · ${transportName(u)} · <code>${html(u.id)}</code></p></div>
    </div>
    <div class="exit-buttons">
     <button type="button" class="exit-probe" data-check-upstream="${html(u.id)}" aria-label="核验一次 · ${html(title)}" ${on?"":"disabled"}>${icon("test")}核验一次</button>
     <button type="button" class="${u.enabled?"flat danger":"link"}" data-toggle-upstream="${html(u.id)}" aria-label="${u.enabled?"停用":"启用"} · ${html(title)}">${u.enabled?"停用":"启用"}</button>
    </div>
   </div>
   <p class="exit-security ${u.transport==="tls"?"":"caution"}">${icon(u.transport==="tls"?"lock":"info")}<span>${note}</span></p>
   ${review?`<p class="scope-note">${review}</p>`:""}
   <div class="exit-scope"><h3>允许的完整域名 <span class="caption">· ${u.domains.length} 项</span></h3>
    <div class="exit-domains">${u.domains.map(d=>`<code>${html(d)}</code>`).join("")||"<small>未登记可用域名</small>"}</div>
   </div>
   <div class="exit-last"><span>自有 HTTPS 测试</span><div class="inline" id="probe-${html(u.id)}" role="status">${probeSummary(u)}</div></div>
  </section>`;
}
function upstreamsView(){
  const list=upstreams();
  $("view").innerHTML=`<div class="exit-intro">
   <div class="row"><h2>已登记出口</h2>${tag(list.filter(exitEnabled).length+" / "+list.length+" 已启用","accent")}</div>
   <p>手动核验只向部署时指定的自有 HTTPS 服务发起一次请求。结果仅代表当次测试，不会更改分流策略。</p>
  </div><div id="exit-note" role="status">${versionNotice()}</div>
  ${list.map(upstreamCard).join("")||`<section class="card">${empty("upstream","暂无网络出口","请在受信任的部署配置中登记出口和允许的完整域名。")}</section>`}
  <p class="note">在“分流策略”中为端口选择出口。连接失败时保留原选择，不会自动切换出口。停用或超出授权范围的请求无法使用该出口。地址和凭据只在服务器端管理。</p>`;
  for(const b of all("[data-check-upstream]"))b.onclick=()=>checkUpstream(upstreamFor(b.dataset.checkUpstream));
  for(const b of all("[data-toggle-upstream]"))b.onclick=()=>toggleUpstream(upstreamFor(b.dataset.toggleUpstream));
  syncExitControls();
}
function selectTarget(t) {
  selected=t;draft=structuredClone(state.plans[keyFor(t)]);
  focusRow=draft.rules.length?0:-1;render();
}
function render(){
  if(!state)return;
  if(resize)resize.disconnect();
  const tabs=[
    ["routes","分流策略","route"],
    ...(!isSite()&&Array.isArray(state.upstreams)?[["upstreams","网络出口","upstream"]]:[]),
    ...(state.web?.allowClients?[["web","应用接入","globe"]]:[]),
    ["grants",isSite()?"服务器绑定":"设备授权",isSite()?"plug":"key"],
    [isSite()?"verify":"catalog",isSite()?"链路验证":"服务目录",isSite()?"test":"layers"],
    ...(!isSite()?[["device","终端验证","test"]]:[]),
    ...(isSite()&&state.hasReport?[["report","本机检查","shield"]]:[]),
    ["history","操作记录","history"]
  ];
  if(!tabs.some(t=>t[0]===page))page="routes";
  $("role").textContent=isSite()?"局域网端":"服务器端";
  $("instance").textContent=state.title;
  const count=availableTargets().length;
  $("access-scope").textContent=count+" 个可管理端口 · "+state.sites.length+" 个站点";
  $("navigation").innerHTML=tabs.map(([id,title,mark])=>
    `<button data-page="${id}" ${page===id?'class="active" aria-current="page"':""}>${icon(mark)}${title}</button>`).join("");
  all("nav button").forEach(b=>b.onclick=()=>{
    if(b.dataset.page!==page)requestTransition(()=>{page=b.dataset.page;render();window.scrollTo(0,0);$("content").focus({preventScroll:true})});
  });
  $("overline").textContent=state.title+"  /  "+(isSite()?"局域网":"服务器");
  $("title").textContent=tabs.find(t=>t[0]===page)[1];
  document.title=$("title").textContent+" · Pathloom";
  $("revision").textContent="配置 v"+state.version+" · "+new Date(state.now*1000).toLocaleTimeString("zh-CN",{hour12:false})+" 更新";
  $("actions").replaceChildren();$("view").replaceChildren();
  paintGateway();
  ({routes:routesView,upstreams:upstreamsView,web:webView,grants:grantsView,catalog:catalogView,device:measureView,verify:verifyView,report:reportView,history:historyView})[page]();
}
const portJack=`<svg class="jack" viewBox="0 0 46 34" aria-hidden="true">
 <rect x="1" y="1.5" width="44" height="31" rx="5" fill="currentColor" fill-opacity=".13" stroke="currentColor" stroke-width="1.5"/>
 <path d="M7 8h32v14h-7v5H14v-5H7Z" fill="currentColor" opacity=".93"/>
 <path d="M11 8v5m3.4-5v5m3.4-5v5m3.4-5v5m3.4-5v5m3.4-5v5m3.4-5v5m3.4-5v5" stroke="white" stroke-opacity=".85" stroke-width="1.8"/></svg>`;
function linkRecord(s) {
  const link=s.checks?.find(c=>c.port===selected.port);
  if(!link)return "按接线记录标注，锁定端口不可修改。";
  const method=link.method==="counters"?"双向计数核对":"现场核线";
  return html("P"+link.port+" · "+link.mbps+" Mb/s "+(link.duplex==="full"?"全双工":"半双工")+" · "+method+"于 "+time(link.at)+"。仅为当时记录。");
}
function ports() {
  let s=siteOf(selected);
  return `<section class="card">
   <div class="card-head"><div class="inline"><h2>${html(s.label)}</h2>
   <span class="mono quiet">${html(s.model)}</span>
   ${state.sites.length>1?`<select class="picker" id="switch-view" aria-label="切换站点">${options(state.sites,selected.site)}</select>`:""}</div>
   <div class="inline">${tag(s.enabled.length+" / 8 已授权","accent")}
    ${availableTargets().length>1?button("batch","批量应用","layers","link"):""}</div></div>
   <div class="ports" aria-label="端口选择">${s.labels.map((label,i)=>{
    const active=i+1===selected.port,enabled=s.enabled.includes(i+1);
    return `<button type="button" data-port="${i+1}" class="port ${active?"active":""}" ${enabled?"":"disabled"} aria-pressed="${active}" title="P${i+1} · ${html(label)} · ${enabled?"可编辑":"只读"}">
      <span class="row"><b>P${i+1}</b>${!enabled?icon("lock"):active?icon("check"):""}</span>${portJack}<span>${html(label)}</span></button>`;
   }).join("")}</div>
   <div class="port-info"><span class="inline">${icon("info")}${linkRecord(s)}</span>
   <span>正在编辑 <strong>P${selected.port} · ${html(s.labels[selected.port-1])}</strong></span></div>
  </section>`;
}
function setupPorts() {
  if($("switch-view")) $("switch-view").onchange=e=>{
    const next=state.sites.find(s=>s.id===e.target.value);
    requestTransition(()=>selectTarget({site:next.id,port:next.enabled[0]}),()=>e.target.value=selected.site);
  };
  all(".port:not(:disabled)").forEach(b=>b.onclick=()=>{
    const port=Number(b.dataset.port);
    if(port!==selected.port)requestTransition(()=>selectTarget({site:selected.site,port}));
  });
  if($("batch"))$("batch").onclick=batch;
}

function scopeBoundary(){
  return isSite()
    ? `<section class="scope-boundary" role="note"><strong>当前是主机内过渡边界</strong><span>整机公网 IPv4 由 Ubuntu 的加密网关接管；下面的规则只影响通过 Chain 入口交付的专用浏览器与命令行。修改这里不会改变 Claude Desktop、系统更新或其他普通程序的出口。真正位于 PC 外的交换机级网关尚未部署。</span></section>`
    : `<section class="scope-boundary" role="note"><strong>这里管理显式交付给 Chain 的应用流量</strong><span>普通主机经 IPsec 到达的整机转发由独立网关规则处理，不受下方域名规则或 ISP 固定出口控制。上行连接失败时保留原选择，不回退到直连或其他 ISP。外部网关接入组尚未交付。</span></section>`;
}


// URL paths and query strings may contain secrets. Only send the hostname.
function ruleHost(value) {
  const text=value.trim();
  if (!text || text.length>1024 || /[\\\s\x00-\x1f\x7f]/.test(text)) throw Error("请使用完整域名或 HTTP(S) 网址");
  if(!/^https?:\/\//i.test(text)){
    if(/[/:@?%#]/.test(text))throw Error("请检查域名，粘贴链接时请保留 https://");
    return text;
  }
  const authority=text.replace(/^https?:\/\//i,"").split(/[/?#]/,1)[0];
  if(!authority || /[%:@\[\]]/.test(authority))throw Error("网址不能含账号、端口或 IP 字面量");
  let u;
  try{u=new URL(text)}catch{throw Error("无法识别网址")}
  if(!u.hostname || u.username || u.password || u.port)throw Error("无法识别网站域名");
  return u.hostname;
}

function routesView() {
  $("actions").innerHTML=button("save-plan","保存策略","check","primary");
  $("save-plan").onclick=()=>savePlan([selected]);
  $("view").innerHTML=scopeBoundary()+ports()+webStrip()+`
  <section class="card editor">
   <div class="card-head">
    <div><h2>路径编辑器</h2><p>从上到下匹配，第一条命中后停止。</p></div>
    <div class="flex">${button("import","导入规则","import")}${button("export","导出","","flat")}</div>
   </div>
   <div class="board" id="board">
    <svg id="lines" aria-hidden="true"></svg>
    <section><h3>匹配条件</h3><div id="sources"></div></section>
    <section><h3>处理方式</h3><div id="destinations"></div></section>
   </div>
   <div class="board-actions">
    <small id="edit-hint"></small>
    <div class="inline">${button("undo","恢复上版","undo","flat")}${button("discard","放弃草稿","","link")}</div>
   </div>
   <p id="exit-hint" class="exit-hint" hidden></p>
  </section>
  <section class="card">
   <div class="card-head"><div><h2>规则预览</h2><p>按当前草稿匹配，不访问目标。粘贴完整网址时只提交域名。${state.role==="hub"&&state.web?.allowClients?"预览不计入应用的固定出口，端口拒绝始终优先。":""}</p></div></div>
   <form class="inline-form" id="preview">
    <input id="preview-input" required maxlength="1024" autocomplete="off" spellcheck="false" aria-label="预览域名" placeholder="输入域名或粘贴网址">
    <button type="submit">预览路径</button>
   </form>
   <div id="match" role="status" hidden class="check-result"></div>
  </section>`;
  setupPorts();
  $("discard").onclick=()=>{selectTarget(selected);toast("草稿已放弃")};
  $("undo").onclick=()=>confirmAction("恢复上次保存前的策略？","只影响 "+slotName(selected)+"，当前草稿将一并丢弃。恢复操作会生成一个新版本。","恢复上版",async()=>{
    await api("restore",{version:state.version,targets:[selected]});await refresh();toast("已恢复上版")
  });
  $("import").onclick=importRules;
  $("export").onclick=exportRules;
  $("preview").onsubmit=event=>{
    event.preventDefault();
    const node=$("match");
    busy(event.submitter,async()=>{
      const candidate=JSON.stringify(draft);
      try {
        const p=await api("preview",{target:selected,domain:ruleHost($("preview-input").value),plan:draft});
        if(candidate!==JSON.stringify(draft))return;
        const detail=previewDetail(p);
        node.textContent=p.name+"  →  "+(p.match.index?"规则 "+p.match.index:"默认规则")+"  →  "+actionName(p.match.action)+"。"+detail+"。";
        node.className="check-result";
      }catch(e){node.textContent=e.message;node.className="check-result error"}
      node.hidden=false;
    });
  };
  $("preview-input").oninput=()=>$("match").hidden=true;
  graph();
}
function mini(key,text,handler,disabled=false){
  return `<button class="square mini" type="button" title="${text}" aria-label="${text}" data-command="${handler}" ${disabled?"disabled":""}>${icon(key)}</button>`;
}
function sourceNode(r,i) {
  const def=i===-1;
  return `<div class="node source ${i===focusRow?"current":""}" data-row="${i}" data-action="${html(r.action)}" draggable="true">
    <span class="num">${def?icon("layers"):String(i+1).padStart(2,"0")}</span>
    <button type="button" class="node-main" aria-pressed="${i===focusRow}" data-command="focus">
      <span class="name"><strong>${def?"其余已登记服务":html(r.value)}</strong><small>${def?"默认规则":r.kind==="DOMAIN"?"完整域名":"域名及子域"} · ${html(actionName(r.action))}</small></span>
    </button>
    <div class="tools">${def?"":mini("up","上移","up",i===0)+mini("down","下移","down",i===draft.rules.length-1)}${mini("edit",def?"编辑默认规则":"编辑第 "+(i+1)+" 条规则","edit")}</div>
    <i class="connector out"></i>
  </div>`;
}
function scheduleLines(){cancelAnimationFrame(frame);frame=requestAnimationFrame(drawLines)}
function drawLines() {
  const svg=$("lines");
  if(!svg||!svg.clientWidth)return;
  const board=svg.getBoundingClientRect(),clip=$("sources").getBoundingClientRect();
  const right=$("destinations").getBoundingClientRect();
  const edges=[];
  for(const source of all(".source[data-row]")){
    const destination=$("node-"+source.dataset.action);
    if(!destination)continue;
    const p=source.querySelector(".out").getBoundingClientRect();
    const q=destination.querySelector(".in").getBoundingClientRect();
    if(p.y<clip.top||p.y>clip.bottom||q.y<right.top||q.y>right.bottom)continue;
    const x=p.x+p.width/2-board.x,y=p.y+p.height/2-board.y;
    const i=q.x+q.width/2-board.x,j=q.y+q.height/2-board.y;
    const bend=(i-x)*.52;
    const path=document.createElementNS("http://www.w3.org/2000/svg","path");
    path.setAttribute("d",`M${x},${y} C${x+bend},${y} ${i-bend},${j} ${i},${j}`);
    if(source.classList.contains("current")) path.classList.add("selected");
    if(source.dataset.action==="deny") path.classList.add("denied");
    edges.push(path);
  }
  svg.replaceChildren(...edges.sort((a,b)=>Number(a.classList.contains("selected"))-Number(b.classList.contains("selected"))));
}
function graph() {
  if(!draft||!$("sources"))return;
  const src=$("sources"),dest=$("destinations");
  const position=src.scrollTop,destPosition=dest.scrollTop,targets=actions();
  src.classList.toggle("long",draft.rules.length>4);
  dest.classList.toggle("long",targets.length>5);
  src.innerHTML=draft.rules.map(sourceNode).join("")+
    button("add","新增规则","plus","add-rule")+sourceNode({action:draft.default},-1);
  const active=focusRow===-1?draft.default:draft.rules[focusRow].action;
  dest.innerHTML=targets.map(a=>`<button class="node target ${a.id===active?"connected":""} ${a.upstream?"upstream-node":""} ${a.off?"off":""}" id="node-${html(a.id)}" data-target="${html(a.id)}" aria-pressed="${a.id===active}">
   <i class="connector in"></i><span class="node-icon">${icon(a.icon)}</span>
   <span class="name"><strong>${html(a.label)}</strong><small>${html(a.note)}</small></span>${a.id===active?icon("check"):""}</button>`).join("");
  $("add").onclick=()=>editRule(draft.rules.length);
  $("add").disabled=draft.rules.length>=128;
  $("edit-hint").textContent=(dirty()?"草稿未保存。":"")+"选择条件后点击处理方式或拖动连线。出口不可用时保留原选择。";
  $("save-plan").disabled=!dirty();
  $("discard").hidden=!dirty();
  $("undo").hidden=!state.undo[keyFor(selected)];
  $("match").hidden=true;
  const hint=exitRuleHint(upstreamFor(active));
  $("exit-hint").textContent=hint;$("exit-hint").hidden=!hint;
  let dragging=null;
  for (const node of all(".source[data-row]")) {
    const i=Number(node.dataset.row);
    node.ondragstart=e=>{dragging=i;e.dataTransfer.setData("text/plain",String(i));e.dataTransfer.effectAllowed="link"};
    node.ondragend=()=>{dragging=null;all(".drag-over").forEach(x=>x.classList.remove("drag-over"))};
    node.onclick=e=>{
      const cmd=e.target.closest("button")?.dataset.command||"focus";
      if(cmd==="edit")return editRule(i);
      if(cmd==="up"||cmd==="down"){
        const n=i+(cmd==="up"?-1:1);
        if(i<0||n<0||n>=draft.rules.length)return;
        [draft.rules[n],draft.rules[i]]=[draft.rules[i],draft.rules[n]];
        focusRow=n;
      }else{focusRow=i}
      graph();
      document.querySelector(".source.current button.node-main")?.focus({preventScroll:true});
    };
  }
  for(const b of all(".target[data-target]")){
    const choose=()=>{if(focusRow===-1)draft.default=b.dataset.target;else draft.rules[focusRow].action=b.dataset.target;graph();$("node-"+b.dataset.target)?.focus({preventScroll:true})};
    b.onclick=choose;
    b.ondragover=e=>{if(dragging!==null){e.preventDefault();b.classList.add("drag-over");e.dataTransfer.dropEffect="link"}};
    b.ondragleave=()=>b.classList.remove("drag-over");
    b.ondrop=e=>{e.preventDefault();if(dragging!==null){focusRow=dragging;choose()}};
  }
  src.scrollTop=position;
  dest.scrollTop=destPosition;
  const picked=$("node-"+active);
  if(picked&&dest.scrollHeight>dest.clientHeight){
    const frame=dest.getBoundingClientRect(),box=picked.getBoundingClientRect();
    if(box.top<frame.top)dest.scrollTop-=frame.top-box.top;
    if(box.bottom>frame.bottom)dest.scrollTop+=box.bottom-frame.bottom;
  }
  src.onscroll=scheduleLines;dest.onscroll=scheduleLines;
  if(resize)resize.disconnect();
  resize=new ResizeObserver(scheduleLines);
  for(const el of [$("board"),src,dest])resize.observe(el);
  scheduleLines();
}
function editRule(i) {
  const def=i===-1, old=draft.rules[i];
  const current=def?draft.default:old?.action||"direct";
  const choices=[{id:"DOMAIN",label:"完整域名"},{id:"DOMAIN-SUFFIX",label:"域名及其子域"}];
  let body=def?"":`<label>域名或网址<input id="rule-name" required maxlength="1024" spellcheck="false" autocomplete="off" value="${html(old?.value)}" placeholder="docs.example.test"></label>
    <label>匹配范围<select id="rule-kind">${options(choices,old?.kind)}</select></label>`;
  const choicesById=actions().map(a=>{
    const u=upstreamFor(a.id);
    return u?{id:a.id,label:upstreamLabel(u)+" · "+a.id+(a.off?"（"+exitState(u)+"）":"")}:a;
  });
  body+=`<label>处理方式<select id="rule-action">${options(choicesById,current)}</select></label>
   <p id="action-scope" class="note" hidden></p>
   <p class="hint">${icon("info")}${def?"未命中任何规则时生效。只有登记过的目标能被访问。":"粘贴网址只提取域名。规则覆盖这个域名的所有路径，路径、参数和片段留在本页。具体例外请放在宽泛规则前。"}</p>`;
  if(old)body+=`<label>顺序<input id="rule-order" type="number" min="1" max="${draft.rules.length}" value="${i+1}" required></label>`;
  dialog(def?"编辑默认规则":old?"编辑规则":"新增规则",body,"更新草稿",async()=>{
    const copy=structuredClone(draft),action=$("rule-action").value;
    let pos=i;
    if(def)copy.default=action;else{
      const value=ruleHost($("rule-name").value);
      const kind=$("rule-kind").value;
      if(old){copy.rules.splice(i,1);pos=Number($("rule-order").value)-1}
      copy.rules.splice(pos,0,{kind,value,action});
      const preview=await api("preview",{target:selected,plan:copy,domain:value});
      copy.rules[pos].value=preview.name;
    }
    draft=copy;focusRow=pos;graph();
    document.querySelector(".source.current")?.scrollIntoView({block:"nearest"});
  },{extra:old?button("remove-rule","移除","","danger"):""});
  const explain=()=>{
    const u=upstreamFor($("rule-action").value);
    $("action-scope").hidden=!u;
    $("action-scope").textContent=u?exitRuleHint(u)+" 超出范围的请求会停止，后缀规则不能扩大授权。":"";
  };
  $("rule-action").onchange=explain;explain();
  if(!def){
    const field=$("rule-name");
    const hint=document.createElement("small");
    hint.className="quiet";hint.setAttribute("role","status");field.after(hint);
    field.oninput=()=>{try{hint.textContent=field.value?"将使用 "+ruleHost(field.value):""}catch{hint.textContent="请检查输入"}};
  }
  if(old)$("remove-rule").onclick=()=>{draft.rules.splice(i,1);focusRow=-1;$("modal").close();graph()};
}
function exportText(){
  const act=id=>id==="direct"?"DIRECT":id==="deny"?"REJECT":id;
  return [...draft.rules.map(r=>[r.kind,r.value,act(r.action)].join(",")),"MATCH,"+act(draft.default)].join("\n");
}
function importRules(){
  const exits=upstreams();
  dialog("导入分流规则",`<p>支持 DOMAIN、DOMAIN-SUFFIX 和结尾的 MATCH。每行一条，整份校验通过后才替换草稿。</p>
    <label>规则文本<textarea id="import-data" class="mono" rows="8" required spellcheck="false" maxlength="32768" placeholder="DOMAIN,docs.example.test,DIRECT&#10;MATCH,REJECT"></textarea></label>
    <p class="quiet">可用动作包括 ${html(actions().map(o=>o.id==="direct"?"DIRECT":o.id==="deny"?"REJECT":o.id).join(" · "))}</p>
    ${exits.length?`<div class="exit-ids"><p>导入和导出均使用出口 ID。导入不会创建出口或扩大域名范围。</p>
      ${exits.map(u=>`<div class="row"><code>${html(u.id)}</code><span>${html(upstreamLabel(u))}${exitEnabled(u)?"":" · "+exitState(u)}</span></div>`).join("")}</div>`:""}`,
    "校验并导入",async()=>{const result=await api("parse",{source:$("import-data").value});draft=result;focusRow=draft.rules.length?0:-1;graph();toast("已导入草稿，保存后生效")});
}
function exportRules() {
  const blob=new Blob([exportText()+"\n"],{type:"text/plain;charset=utf-8"});
  const url=URL.createObjectURL(blob);
  const link=document.createElement("a");link.href=url;link.download="pathloom-"+selected.site+"-p"+selected.port+(dirty()?"-draft":"")+".txt";
  document.body.append(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(url),5000);
  if(usedExits(draft).length)toast("规则文件仅引用出口 ID，不包含地址、凭据或授权。");
}
function savePlan(targets){
  const names=targets.map(slotName).join("、");
  const exits=usedExits(draft);
  const extra=exits.length?" 选用出口“"+exits.map(displayExit).join("、")+"”。停用或不在出口范围的请求将停止。":"";
  confirmAction("保存这份分流策略？","将替换 "+names+" 的策略，共 "+draft.rules.length+" 条条件。未命中时选择“"+actionName(draft.default)+"”。其他端口不变。"+extra,"确认保存",async()=>{
    await api("plan",{version:state.version,targets,plan:draft});await refresh();toast("策略已保存，后续受控请求将使用新版本")
  });
}
function batch(){
  dialog("批量应用草稿",`<p>勾选需要使用相同策略的端口。未开放的端口不会出现在此处。</p>${state.sites.map(s=>`<fieldset><legend>${html(s.label)}</legend>${s.enabled.map(port=>`<label class="check"><input type="checkbox" name="batch" value="${html(s.id)}/${port}" ${s.id===selected.site && port===selected.port?"checked":""}>P${port} · ${html(s.labels[port-1])}</label>`).join("")}</fieldset>`).join("")}`,"核对范围",async()=>{
    const list=all("input[name=batch]:checked").map(b=>targetOf(b.value));
    if(!list.length)throw new Error("至少选择一个端口");
    savePlan(list);return false;
  });
}


function grantStatus(g,suspended=false) {
  if(g.revoked) return tag("已撤销","bad");
  if(suspended)return tag("已暂停","bad");
  if(g.expires<=now()||(!g.activated&&g.redeemBy<=now()))return tag("已到期","review");
  if(!g.activated)return tag("待配对","accent");
  if(g.used>=g.limit)return tag("额度用尽","review");
  return tag("有效","ok");
}
function rowGrant(g,link) {
  const enabled=!g.revoked && g.expires>now() && (g.activated||g.redeemBy>now());
  const title=link?state.peers.find(p=>p.id===link.server)?.label:g.name;
  return `<div class="list-row">
    <div class="node-icon">${icon(link?"server":"key")}</div>
    <div class="main">
      <div class="inline"><h3>${html(title)}</h3>${grantStatus(g,link?.suspended)}</div>
      <p>${html(slotName(g.target))} · ${g.domains.length} 项服务 · ${g.activated?"截止 "+time(g.expires):"配对截止 "+time(g.redeemBy)}</p>
      <progress class="meter" max="${Number(g.limit)}" value="${Number(g.used)}" aria-label="已计量额度"></progress>
      <small>${bytes(g.used)} / ${bytes(g.limit)} · ${html(g.domains.join("、"))}</small>
      ${grantExits(g)}
    </div>
    <div class="stack">${link
      ? button("sync-"+g.id,"同步","refresh","flat")+button("unlink-"+g.id,"解除绑定","","danger")
      : (enabled?button("edit-"+g.id,"编辑","edit","flat"):"")+(!g.revoked?button("revoke-"+g.id,"撤销","","danger"):"")}</div>
  </div>`;
}
function grantsView(){
  const local=isSite(),items=local?state.bindings.map(b=>b.info):state.grants;
  if(!local||state.peers.length) $("actions").innerHTML=button("create-grant",local?"绑定服务器":"新建授权","plus","primary");
  $("view").innerHTML=`<div class="kpis">
    ${kpi(local?"已绑定":"现有授权",items.length,local?"按端口分别授权":"包含待配对与已停用")}
    ${kpi("可用授权",local?state.bindings.filter(b=>!b.suspended&&authorized(b.info)).length:items.filter(authorized).length,"按最近同步信息统计")}
    ${kpi("已计量",bytes(items.reduce((acc,g)=>acc+g.used,0)),"列表内已批准字节")}
  </div>
  <section class="card">
   <div class="card-head"><div><h2>${local?"已绑定的服务器":"端口授权"}</h2><p>${local?"此处为最近同步的额度。同步向服务器核对授权与已批准用量，不请求业务内容。":"每份授权仅对应一个站点与端口，可分别设置服务、额度和到期日。"}</p></div></div>
   ${scopeNote()}
   <div class="list">${items.length ?
    (local?state.bindings.map(b=>rowGrant(b.info,b)):items.map(g=>rowGrant(g,null))).join(""):
    empty(local?"plug":"key",local?"尚未绑定服务器":"尚无设备授权",local?"使用服务器端签发的配对码，将授权绑定到指定端口。":"先给已授权的端口签发配对码，再到局域网端绑定。")}</div>
  </section>
  <p class="note">${local?"本地解除只移除本机凭据。如需彻底停用，请在服务器端撤销。过期、超额或撤销的授权无法使用。连接失败不改变已选服务器。":"配对码 5 分钟内有效，仅展示一次。固定服务按响应正文计量，HTTPS 代理按两个方向的隧道字节计量。传输中断时，已批准的字节仍会占用额度。"}</p>`;
  if($("create-grant"))$("create-grant").onclick=()=>local?pairDialog():grantDialog();
  if(local) {
    for(const link of state.bindings){
      const g=link.info;
      const apply=async action=>{
        try{
          await api(action,{version:state.version,target:g.target,server:link.server});
        }catch(e){if(state)await refresh();throw e}
        await refresh();toast(action==="refresh"?"已同步授权":"已解除本机绑定");
      };
      $("sync-"+g.id).onclick=e=>busy(e.currentTarget,()=>apply("refresh"));
      $("unlink-"+g.id).onclick=()=>confirmAction("解除这份绑定？","将删除 "+slotName(g.target)+" 的本机凭据。已有的分流规则会保留，相关请求将被阻止。","解除绑定",()=>apply("unpair"),true);
    }
  }else{
    for(const g of items){
      if($("edit-"+g.id))$("edit-"+g.id).onclick=()=>grantDialog(g);
      if($("revoke-"+g.id))$("revoke-"+g.id).onclick=()=>confirmAction("撤销设备授权？","“"+g.name+"”将立即失效。需要重新签发和配对才能再次访问。","确认撤销",async()=>{
        await api("revoke",{version:state.version,id:g.id});await refresh();toast("授权已撤销")
      },true);
    }
  }
}
function grantDialog(g) {
  const names=[...new Set([...state.catalog.map(o=>o.domain),...(state.web?.domains||[])])];
  const target=g?g.target:selected;
  dialog(g?"调整设备授权":"新建设备授权",`
   <label>授权备注<input id="grant-name" maxlength="40" required value="${html(g?.name||siteOf(target).labels[target.port-1])}"></label>
   <label>站点与端口<select id="grant-target" ${g?"disabled":""}>${options(availableTargets().map(t=>({id:keyFor(t),label:slotName(t)})),keyFor(target))}</select></label>
   <fieldset><legend>授权服务</legend>${scopeNote()}${names.length?names.map(name=>scopeChoice(name,"grant-domain",g?.domains.includes(name))).join(""):"尚未配置服务"}</fieldset>
   <div class="two"><label>从现在起有效天数<input id="grant-days" type="number" required min="1" max="365" value="${g?Math.max(1,Math.ceil((g.expires-now())/86400)):30}"></label>
   <label>总额度（MiB）<input id="grant-limit" type="number" required min="0.0000009" max="1048576" step="any" value="${g?g.limit/1048576:10}"></label></div>
   <p class="quiet">${g?"已用额度不会清零。调整后，请到局域网端同步授权。":"额度按固定服务正文和 HTTPS 隧道双向字节计量。配对成功后，管理密钥仍由管理员保管。"}</p>`,
   g?"更新授权":"生成配对码", async()=>{
    const domains=all("input[name=grant-domain]:checked").map(c=>c.value);
    if(!domains.length)throw new Error("请选择至少一项服务");
    const result=await api("issue",{
      version:state.version,id:g?.id||"",name:$("grant-name").value.trim(),
      target:targetOf($("grant-target").value),days:Number($("grant-days").value),
      limit:Math.round(Number($("grant-limit").value)*1048576),domains
    });
    if(result.code){
      const room=slotName(result.grant.target);
      dialog("一次性配对码",`<p>在局域网控制台选择“服务器绑定”，为 ${html(room)} 输入这段配对码。</p>
        <p class="secret" id="grant-code">${html(result.code)}</p>
        <p class="note warning">${time(result.grant.redeemBy)} 前有效，仅展示一次。请勿通过公开渠道分享。</p>`,"我已保存",async()=>{});
      $("cancel-dialog").hidden=true;
      try{await refresh()}catch{toast("配对码已生成，请保存后手动刷新",true)}
      return false;
    }
    await refresh();toast("授权已更新");
  });
  bindScope("grant-target");
}
function pairDialog(){
  dialog("绑定服务器",`
    <label>站点与端口<select id="pair-target">${targetOptions()}</select></label>
    <label>已登记的服务器<select id="pair-peer">${options(state.peers,state.peers[0]?.id)}</select></label>
    <label>一次性配对码<input type="password" id="pair-code" autocomplete="off" required maxlength="100" placeholder="从服务器控制台获取"></label>
    <p class="hint">${icon("lock")}只向部署时登记的 HTTPS 地址提交。站点和端口必须与签发范围一致。</p>`,
    "验证并绑定",async()=>{
     await api("pair",{version:state.version,target:targetOf($("pair-target").value),server:$("pair-peer").value,code:$("pair-code").value.trim()});
     $("pair-code").value="";await refresh();toast("已建立绑定");
   });
}
function catalogView(){
  $("view").innerHTML=`<section class="card">
    <div class="card-head"><div><h2>自有服务</h2><p>只读目录。通过部署配置登记服务，不能在网页中指定任意上游地址。</p></div>${tag(state.catalog.length+" 个条目")}</div>
    <div class="list">${state.catalog.map(o=>`<div class="list-row"><div class="node-icon">${icon("server")}</div><div class="main">
      <h3>${html(o.label)}</h3><p class="mono">${html(o.domain)}</p></div>${tag(actionName(o.group),"accent")}</div>`).join("")||empty("layers","目录为空","请在服务器配置中登记自有服务。")}</div>
  </section><p class="note">这里的域名是匹配用的服务名称。服务器只会读取登记过的固定路径。更换服务地址后需要重新核对授权。</p>`;
}
function usableNames(){
  const set=new Set(state.catalog.map(o=>o.domain));
  for(const link of currentLinks())for(const name of link.info.domains)if(!state.web?.domains.includes(name))set.add(name);
  return [...set];
}
function verifyView(){
  const names=usableNames();
  $("view").innerHTML=ports()+`<section class="card">
   <div class="card-head"><div><h2>发起一次受控请求</h2><p>用已保存的策略读取登记服务，仅展示处理方式、耗时和正文字节数。</p></div></div>
   ${names.length?`<form id="run" class="inline-form"><select id="run-name" aria-label="选择已登记服务">${options(names.map(n=>({id:n,label:n})),names[0])}</select><button type="submit" class="primary">${icon("test")}验证一次</button></form>
   <div id="run-result" role="status" class="check-result" hidden></div>`:empty("test","暂无可验证服务","请先登记服务或配对服务器。")}
  </section><p class="note">这是一次真实请求。通过服务器授权的响应会按已批准的字节计量。失败时不自动重试，也不会改走其他出口。</p>`;
  setupPorts();
  if($("batch"))$("batch").hidden=true;
  if($("run"))$("run").onsubmit=e=>{
   e.preventDefault();
   const output=$("run-result"),domain=$("run-name").value;
   busy(e.submitter,async()=>{
    output.textContent="正在核对已保存策略与授权…";output.className="check-result";output.hidden=false;
    try{
      const result=await api("run",{target:selected,domain});
      output.textContent=domain+"  →  "+actionName(result.match.action)+" · "+result.bytes+" B · "+result.ms+" ms。已完成一次请求。";
    }catch(e){output.textContent=e.message;output.className="check-result error"}
   });
  };
}
function historyView(){
  const eventLabels={
    "upstream.enable":"启用网络出口","upstream.disable":"停用网络出口","upstream.check":"核验网络出口",
    "client.assign":"指定受管程序授权","client.detach":"暂停受管程序授权","client.save":"保存应用授权","client.rotate":"轮换应用密钥","client.revoke":"撤销应用授权","web.connect":"建立 HTTPS 通道",
    "policy.save":"保存分流策略","policy.restore":"恢复分流策略","service.read":"批准服务响应",
    "grant.issue":"签发配对码","grant.update":"调整授权","grant.redeem":"完成配对",
    "grant.revoke":"撤销授权","device.pair":"绑定服务器","device.refresh":"同步授权","device.unpair":"解除绑定"
  };
  const scope=e=>{
    const t=targetOf(String(e.scope||""));
    if(siteOf(t)&&t.port>=1&&t.port<=8)return slotName(t);
    return e.action.startsWith("upstream.")?"网络出口":"控制台";
  };
  $("view").innerHTML=`<section class="card">
   <div class="card-head"><div><h2>近期操作</h2><p>保留最近 100 条成功变更和受控读取。记录中没有请求正文、域名或配对码。</p></div></div>
   <div class="list">${state.events.map(e=>`<div class="list-row"><div class="node-icon">${icon(e.action==="service.read"?"globe":e.action.startsWith("policy.")?"route":"key")}</div><div class="main">
   <h3>${html(eventLabels[e.action]||"管理操作")}</h3><p>${html(scope(e))}</p></div><time>${time(e.at)}</time></div>`).join("")||empty("history","尚无操作","保存策略、绑定设备或读取服务后，记录会显示在这里。")}</div></section>`;
}
function checkOptions(){
  const cfg=state.observations;
  if(!cfg?.ready)return;
  const disabled=new Set(cfg.settings.disabled);
  dialog("选择本机核查项",`<p>只对这台控制器的可选观察生效。关闭不会放行网络请求，也不会关闭相关应用。未列出的基础检查始终保留。</p>
    <fieldset><legend>可选观察</legend><div class="check-list">${cfg.options.map(o=>`<label class="check"><input type="checkbox" name="watch" value="${html(o.id)}" ${disabled.has(o.id)?"":"checked"}>${html(o.label)}</label>`).join("")}</div></fieldset>
    <div class="row">${button("watch-all","全部开启","","link")}${button("watch-none","只保留基础项","","flat")}</div>`,
    "保存检查范围",async()=>{
      const ids=all("input[name=watch]").filter(n=>!n.checked).map(n=>n.value);
      if(ids.length===disabled.size && ids.every(id=>disabled.has(id)))return;
      await api("observations",{revision:cfg.settings.revision,disabled:ids});
      await refresh();toast("已保存检查范围，等待本机更新结果");
    });
  $("watch-all").onclick=()=>all("input[name=watch]").forEach(n=>n.checked=true);
  $("watch-none").onclick=()=>all("input[name=watch]").forEach(n=>n.checked=false);
}
function reportView(){
  const cfg=state.observations;
  if(cfg?.ready){
    $("actions").innerHTML=button("choose-checks","检查范围","layers");
    $("choose-checks").onclick=checkOptions;
  }
  if(!state.reportAt){
    $("view").innerHTML=`<section class="card">${empty("shield","还没有可靠的本机报告","请核对报告来源、生成时间与文件权限。未收到报告不能视为通过。")}</section>`;return;
  }
  let notice="";
  if(cfg&&!cfg.ready)notice='<p class="note warning">无法确认观察范围，请核对本地设置文件。暂不允许修改。</p>';
  else if(cfg&&!cfg.applied)notice='<p class="note warning">已保存新范围，下面仍是上次结果。等待本机核查完成后请刷新。</p>';
  else if(cfg?.settings.disabled.length){
    const names=cfg.options.filter(q=>cfg.settings.disabled.includes(q.id)).map(q=>q.label);
    notice=`<p class="note">已关闭 ${names.length} 项观察，包括${html(names.join("、"))}。这些项目不计入结果。</p>`;
  }
  const list=state.checks||[],groups={review:"待复核",unknown:"未确认",pass:"符合预期"};
  const counts=k=>list.filter(q=>q.status===k).length;
  $("view").innerHTML=`<div class="kpis">${kpi("符合预期",counts("pass"),"只代表指定检查条件")}${kpi("待复核",counts("review"),"可能包含正常使用")}${kpi("未确认",counts("unknown"),"需要其他观察手段")}</div>
   ${notice}<section class="card"><div class="card-head"><div><h2>本机核查结果</h2><p>更新于 ${time(state.reportAt)} · 仅本机保存</p></div>
   <div class="filters">${Object.entries({all:"全部",...groups}).map(([k,label])=>`<button data-filter="${k}" class="${k===showFilter?"active":""}">${label}</button>`).join("")}</div></div>
   ${now()-state.reportAt>900?'<p class="note warning">本次观察已超过 15 分钟，请重新核查。</p>':""}
   <div class="list">${Object.keys(groups).flatMap(k=>list.filter(q=>q.status===k&&(showFilter==="all"||showFilter===k))).map(q=>`<div class="list-row">
    <div class="main"><strong>${html(q.summary)}</strong><p class="mono">${html(q.id)}</p></div>${tag(groups[q.status],q.status==="pass"?"ok":q.status==="review"?"review":"")}</div>`).join("")||empty("shield","未发现匹配项","某项缺少观察结果时，不能据此推断其安全。")}</div></section>`;
  all("[data-filter]").forEach(b=>b.onclick=()=>{showFilter=b.dataset.filter;reportView()});
}


$("refresh").innerHTML=icon("refresh");
$("logout").innerHTML=icon("exit")+"退出登录";
$("dismiss").innerHTML=icon("close");
$("dismiss").onclick=()=>$("modal").close();
$("dialog-form").onsubmit=async e=>{
  e.preventDefault();const b=e.submitter||$("dialog-actions").querySelector("[type=submit]");
  if(!modalHandler||b.disabled)return;
  b.disabled=true;
  const action=modalHandler;
  const closed=$("modal");closed.dataset.busy="true";
  $("dismiss").disabled=true;$("cancel-dialog").disabled=true;
  try{
    const result=await action();
    if(result!==false && action===modalHandler)closed.close();
  }catch(err){$("dialog-error").textContent=err.message}
  finally{
    closed.dataset.busy="false";$("dismiss").disabled=false;
    if($("cancel-dialog"))$("cancel-dialog").disabled=false;
    b.disabled=false;
  }
};
$("modal").addEventListener("cancel",e=>{if($("modal").dataset.busy==="true")e.preventDefault()});
$("modal").addEventListener("close",()=>{
  if($("modal").open)return;
  clearTransfer();modalHandler=null;$("dialog-body").replaceChildren();$("dialog-actions").replaceChildren();$("dialog-error").textContent="";
});
$("refresh").onclick=e=>{
  const b=e.currentTarget;
  const next=async()=>{await refresh();toast("状态已更新")};
  if(dirty())requestTransition(next);else busy(b,next);
};
$("logout").onclick=()=>confirmAction("退出当前会话？","未保存的修改将丢弃。已生效的策略和设备授权会继续运行。","退出登录",async()=>{
  await api("logout",{});showLogin();toast("已退出登录")
});
$("login").onsubmit=e=>{
  e.preventDefault();
  busy(e.submitter,async()=>{
    $("login-error").textContent="";
    try{
      await api("login",{key:$("login-key").value.trim(),otp:$("login-otp").value.trim()});
      $("login").reset();await refresh();
    }catch(e){$("login-otp").value="";$("login-error").textContent=e.message}
  });
};
window.addEventListener("beforeunload",e=>{if(dirty()){e.preventDefault();e.returnValue=true}});
window.addEventListener("pageshow",e=>{if(e.persisted)location.reload()});
async function bootstrap(){
  try{
    pageInfo=await api("info");
    try{await refresh()}catch(e){if($("signin").hidden)throw e}
  }catch(e){
    $("loading").innerHTML=`<strong>无法连接控制台</strong><p>${html(e.message)}</p>${button("retry","重新连接","refresh")}`;
    $("retry").onclick=bootstrap;
  }
}
bootstrap();

function measureView(){
  const data=state.measurement;
  const active=data.status!=="idle" && data.ends>now();
  const done=active&&data.status==="verified";
  const pending=active&&!done;
  $("actions").innerHTML=button("new-sample","生成测试链接","plus","primary");
  $("view").innerHTML=`<section class="card">
    <div class="card-head"><div><h2>单次 HTTPS 读取</h2><p>用自己的手机或浏览器核对这台服务器的可达性与响应完整性。</p></div>${active?tag(done?"已核验":"等待终端","accent"):""}</div>
    ${done?`<div class="kpis">${kpi("请求耗时",data.elapsed+" ms","终端计时，含接收")}
      ${kpi("接收大小",bytes(data.bytes),"仅计算测试样本")}
      ${kpi("完整性","通过","SHA-256 一致")}</div>
      <p class="description">已于 ${time(data.received)} 收到回执，至 ${time(data.ends)} 可见。</p>`:
      empty("test",pending?(data.status==="sent"?"已发送样本，等待校验":"等待终端打开一次性链接"):"没有进行中的测试",
      pending?"请在 "+time(data.ends)+" 前完成，稍后刷新查看结果。":"生成链接后，用手机扫描二维码，无需在手机上输入管理密钥。")}
    <div class="row">${button("check-sample","刷新结果","refresh","flat")}
     ${active?button("cancel-sample",done?"清除结果":"停止测试","","danger"):""}</div>
  </section>
  <p class="note">仅从本服务器下载 128 KiB 随机内容，一次性链接有效 5 分钟。不会发放设备授权，不占用端口配额。服务器只在内存中短暂保留状态、时间和大小。耗时由终端报告，不能作为长期带宽指标。</p>`;
  $("check-sample").onclick=e=>busy(e.currentTarget,refresh);
  if(active)$("cancel-sample").onclick=e=>busy(e.currentTarget,async()=>{await api("stop-measurement",{});await refresh()});
  $("new-sample").onclick=()=>confirmAction("生成一次性测试链接？",active?"现有测试或结果将被替换，旧链接随即失效。":"每个链接只能读取一份随机样本，无权访问服务目录和管理功能。","生成链接",async()=>{
    const invite=await api("measurement",{});
    dialog("用终端扫码验证",`<img width="240" height="240" class="measure-qr" src="data:image/png;base64,${html(invite.image)}" alt="一次性终端测试链接">
      <p>也可在受测浏览器打开下面的完整地址。请在 ${time(invite.ends)} 前使用。</p>
      <p class="secret">${html(invite.url)}</p>`,"查看进度",async()=>{await refresh()});
    $("cancel-dialog").hidden=true;
    try{await refresh()}catch{toast("请保存链接后刷新",true)}
    return false;
  });
}


// Only bounded status values are polled. Configuration and inputs stay local
// to the current editor until an operator explicitly refreshes or saves.
const liveReasons={link:"请核对有线接入。",address:"受管地址已发生变化。",route:"请核对已确认的连接路径。",wireless:"发现额外无线连接。",changed:"请在工作站复核接入变化。",filter:"未能确认工作站网络规则，请核对后恢复。",unknown:"暂时无法核对接入。",scope:"授权范围有变化，请管理员核对原始部署配置。",stale:"最近状态已过期。",offline:"状态暂不可用，请检查管理连接。"};
const livePages=new Set(["routes","web","upstreams"]);
const validCount=value=>Number.isSafeInteger(value)&&value>=0;
const stampValid=value=>validCount(value)&&value>0&&value<=8640000000000;
function acceptSnapshot(record,started=Date.now()){
  if(!state)return;
  if(validCount(record.version))remoteVersion=record.version;
  const g=record.gateway;
  clearTimeout(gatewayTimer);
  gatewayUntil=0;
  if(g && typeof g==="object"){
    state.gateway=g;
    gatewayObserved=record.now;
    if(stampValid(g.checked)&&stampValid(record.now)&&g.checked<=record.now){
      const remaining=15-(record.now-g.checked);
      if(remaining>0){
        gatewayUntil=started+remaining*1000;
        const delay=Math.min(remaining*1000,Math.max(0,gatewayUntil-Date.now()));
        gatewayTimer=setTimeout(()=>{gatewayUntil=0;if(state)paintGateway()},delay);
      }
    }
  }
  if(!state.web)return;
  const data=record.web||record;
  if(!data.lease||!data.activity||!stampValid(record.now)){liveUntil=0;return}
  state.web.lease=data.lease;state.web.activity=data.activity;
  const remaining=data.lease.checked>0?Math.max(0,10-(record.now-data.lease.checked)):10;
  liveUntil=started+Math.min(9000,remaining*1000);
}
function gatewayBytes(value){
  if(value<1048576)return bytes(value);
  const unit=value>=2**40?40:value>=2**30?30:20;
  return (value/2**unit).toLocaleString("zh-CN",{maximumFractionDigits:2})+" "+({20:"MiB",30:"GiB",40:"TiB"})[unit];
}
function paintGateway(){
  const card=$("gateway-card"),g=state?.gateway;
  $("footer-hint").textContent=g?"端口按接线记录标注。应用授权与整机通道分别核对，统计范围不同。":"仅处理已授权的服务和应用连接。端口按接线记录标注，普通程序的全部流量未被接管。";
  card.hidden=!g||!livePages.has(page);
  if(card.hidden){delete card.dataset.status;card.replaceChildren();return}
  const workstation=isSite();
  const correct=g.scope===(workstation?"workstation":"hub");
  const dated=correct&&stampValid(g.checked)&&stampValid(gatewayObserved)&&g.checked<=gatewayObserved;
  const counters=["sent","received","blocked","dns"].every(key=>validCount(g[key]));
  const recent=dated&&Date.now()<gatewayUntil;
  const status=recent&&counters&&(g.state==="ready"||g.state==="held")?g.state:"unknown";
  const badge=status==="ready"?tag("已就绪","ok"):status==="held"?tag("需复核","review"):tag("未核实","review");
  const stamp=!dated?"暂无可信时间":time(g.checked)+(recent?"":" · 状态已过期");
  const metric=(key,label,mark,packets=false)=>{
    const n=g[key],valid=status!=="unknown"&&validCount(n);
    const text=!valid?"—":packets?n.toLocaleString("zh-CN")+" 包":gatewayBytes(n);
    return `<div data-counter="${key}"><dt>${icon(mark)}${label}</dt><dd>${html(text)}</dd></div>`;
  };
  const description=workstation?"端口规则只用于已登记的应用与服务。整机通道独立运行，核验结果不改变出口。":"仅显示服务器侧的通道状态。核验结果不改变出口，应用授权另行核对。";
  card.dataset.status=status;
  card.innerHTML=`<div class="gateway-head">
    <div class="inline"><h2 id="gateway-heading">${workstation?"工作站":"服务器"} · 整机加密通道</h2>${badge}</div>
    <small>最近核对 · ${html(stamp)}</small>
   </div>
   <dl class="gateway-metrics">
    ${metric("sent","累计发送","send")}${metric("received","累计接收","receive")}
    ${metric("blocked","累计阻止","deny",true)}${metric("dns","DNS 累计","globe",true)}
   </dl><p class="gateway-note">${status==="unknown"?"当前状态未核实。":""}${description}</p>`;
}
function currentLease(){
  const w=state.web;
  if(Date.now()>=liveUntil)return {ready:false,reason:"offline"};
  return w.lease;
}
function leaseTag(){
  const row=currentLease();
  if(row.reason==="offline")return tag("状态待核对","review");
  if(row.reason==="scope")return tag("授权范围已冻结","review");
  if(row.reason==="not-configured")return tag("已配置 · 无外部状态检查");
  return tag(row.ready?"接入核对通过":"受管外联已暂停",row.ready?"ok":"review");
}
function safetyNotice(){
  const lease=currentLease();
  const message=lease.ready?"":(lease.reason!=="offline"?"受管外联已暂停。":"")+(liveReasons[lease.reason]||"请核对接入状态。");
  const version=remoteVersion!==state.version?" 配置已由其他会话更新。请先保存草稿副本并刷新本页。":"";
  return message||version?`<p class="note warning">${html((message+version).trim())}</p>`:"";
}
function liveMetrics(){
  const a=state.web.activity,separate=!!state.gateway;
  return kpi(separate?"应用会话":"当前会话",a.active,a.accepted+" 次获准连接")+
     kpi(separate?"应用双向用量":"已批准双向字节",bytes(a.counted),"本次服务启动以来")+
     kpi(separate?"应用已阻止":"已阻止",a.denied+a.stopped,"拒绝及主动终止");
}
function paintLive(){
  if(!state)return;
  paintGateway();
  if($("exit-note")){
    $("exit-note").innerHTML=versionNotice();
    syncExitControls();
  }
  if(!state.web)return;
  if($("status-strip"))$("status-strip").innerHTML=stripContent();
  if($("lease-tag"))$("lease-tag").innerHTML=leaseTag();
  if($("status-note"))$("status-note").innerHTML=safetyNotice();
  if($("live-kpis"))$("live-kpis").innerHTML=liveMetrics();
}
async function pollLive(){
  if(livePoll||document.hidden||!state||!(state.web||state.gateway)||!livePages.has(page))return;
  const old=state,started=Date.now();
  livePoll=true;
  try{
    const response=await fetch("/api/live",{cache:"no-store",credentials:"same-origin",mode:"same-origin",referrerPolicy:"same-origin",redirect:"error",signal:AbortSignal.timeout(3500)});
    if(old!==state)return;
    if(response.status===401){showLogin();return}
    if(!response.ok)throw Error();
    const data=await response.json();
    if(old===state)acceptSnapshot(data,started);
  }catch{
    if(old===state){liveUntil=0;gatewayUntil=0}
  }finally{livePoll=false;paintLive()}
}
setInterval(pollLive,4000);
setInterval(()=>{
  if(document.hidden||!state)return;
  const expired=liveUntil&&Date.now()>=liveUntil;
  const old=gatewayUntil&&Date.now()>=gatewayUntil;
  if(expired)liveUntil=0;
  if(old)gatewayUntil=0;
  if(expired||old)paintLive();
},1000);
document.addEventListener("visibilitychange",()=>{if(!document.hidden){paintLive();pollLive()}});
function stripContent(){
  const {activity,domains}=state.web;
  return `<span class="inline">${icon("shield")}${state.gateway?"已登记应用":""}${leaseTag()}</span><span>${domains.length} 个 HTTPS 目标</span><span>${activity.active} 个活动连接</span><span>${bytes(activity.counted)} 双向用量</span>`;
}
function webStrip(){
  if (!state.web) return "";
  return `<div class="web-strip" id="status-strip">${stripContent()}</div><div id="status-note" role="status">${safetyNotice()}</div>`;
}
function clientSummary(c) {
  const chosen=state.web.workload===c.id;
  const live=!state.web.frozen&&!c.revoked&&c.created<=now()&&c.expires>now()&&c.used<c.limit;
  const status=c.revoked?tag("已撤销","bad"):state.web.frozen?tag("暂停","review"):c.created>now()?tag("时间待核对","review"):c.expires<=now()?tag("已到期","review"):c.used>=c.limit?tag("额度用尽","review"):tag("有效","ok");
  return `<div class="client-row" data-client="${html(c.id)}">
   <div class="row">
    <div class="inline"><h3>${html(c.name)}</h3>${status}${chosen?tag("已分配给受管程序","accent"):""}</div>
    <small>${html(slotName(c.target))} · 截止 ${time(c.expires)}</small>
   </div>
   <div class="client-targets">${c.domains.map(d=>clientTarget(c,d)).join("")}</div>
   <progress class="meter" max="${c.limit}" value="${c.used}" aria-label="双向用量"></progress>
   <div class="row"><small>${bytes(c.used)} / ${bytes(c.limit)}</small>
   <div class="inline">
    ${state.web.workloadSocket&&(live||chosen)?button("pick-"+c.id,chosen?"停用本机接入":"用于受管程序","plug","link"):""}
    ${live?button("feed-"+c.id,"订阅地址","duplicate","flat"):""}
    ${!state.web.frozen&&!c.revoked&&c.expires>now()?button("change-"+c.id,"调整","edit","flat")+(live?button("renew-"+c.id,"换密钥","key","flat"):""):""}
    ${!c.revoked?button("remove-"+c.id,"撤销","","danger"):""}
   </div></div>
  </div>`;
}
function webView() {
  const w=state.web;
  $("actions").innerHTML=button("issue-client","新建应用授权","plus","primary");
  const targetRows=w.domains.map(d=>`<div class="row scope-domain"><code>${html(d)}</code>${routeLabel(d,selected)}</div>`).join("");
  $("view").innerHTML=`<div class="kpis" id="live-kpis">${liveMetrics()}</div>
   <div id="status-note" role="status">${safetyNotice()}</div>
   <section class="card">
    <div class="card-head"><div><h2>应用授权</h2><p>每个客户端使用独立凭据。设备撤销、到期或接入异常会终止相关连接。</p></div>
     <span id="lease-tag">${leaseTag()}</span></div>
    ${w.clients.length?w.clients.map(clientSummary).join(""):empty("key","暂无应用授权","先选择端口和目标。服务只接受已登记的 HTTPS 目标及 TCP 443。")}
   </section>
   <section class="card">
    <div class="card-head"><div><h2>已登记的 HTTPS 目标</h2><p>仅展示已保存的端口策略。${isSite()?"访问还需满足授权范围、剩余额度和服务器策略。":"应用可固定其他出口，端口拒绝始终优先。"}</p></div>
     <select id="web-target" aria-label="查看端口策略" class="picker">${targetOptions()}</select></div>
    ${scopeNote()}
    <div class="domain-list">${targetRows}</div>
   </section>
   <p class="note">代理入口 <code>${html(w.endpoint)}</code>。CONNECT 请求只按完整主机名和端口匹配，不会解密目标网站的内容。计量包含加密握手和上、下行数据，可能超过文件大小。</p>`;
  $("web-target").onchange=e=>selectTarget(targetOf(e.target.value));
  $("issue-client").disabled=w.frozen;
  $("issue-client").onclick=()=>clientDialog();
  for(const c of w.clients){
    const id=c.id;
    const click=(prefix,handler)=>{const b=$(prefix+"-"+id);if(b)b.onclick=handler};
    click("change",()=>clientDialog(c));
    click("renew",()=>confirmAction("轮换应用密钥？","旧凭据和已有通道会失效。需要重新下载凭据文件。","轮换",async()=>{
      const result=await api("client/rotate",{version:state.version,id});
      return showExports(result);
    },true));
    click("remove",()=>confirmAction("撤销应用授权？","“"+c.name+"”的配置和订阅会失效。若它正在控制本机受管程序，这些程序的外联会停止。","撤销",async()=>{
      await api("client/revoke",{id,version:state.version});await refresh();toast("已撤销，使用该授权的通道会停止")
    },true));
    click("feed",()=>showFeed(c));
    click("pick",()=>{
      const inUse=w.workload===id;
      confirmAction(inUse?"停用受管程序的网络？":"指定这份应用授权？",inUse?"保留应用凭据，暂停本机专用入口。":"本机专用入口将改用“"+c.name+"”，其他应用凭据和端口策略保持不变。",inUse?"停用":"指定授权",async()=>{
        await api("client/assign",{id:inUse?"":id,version:state.version});await refresh();toast("已更新本机入口");
      },inUse)
    });
  }
}
function clientDialog(item) {
  const t=item?.target||selected;
  const pins=state.role==="hub";
  const policy=pins?'<p class="scope-note">勾选域名后可固定出口，默认按端口策略。端口拒绝优先。固定出口不可用时保留原选择，不会改走别处。</p>':scopeNote();
  dialog(item?"调整应用授权":"新建应用授权",`
    <label>授权名称<input id="web-name" required maxlength="40" placeholder="例如，开发终端" value="${html(item?.name||"")}"></label>
    <label>站点与端口<select id="web-position" ${item?"disabled":""}>${options(availableTargets().map(t=>({id:keyFor(t),label:slotName(t)})),keyFor(t))}</select></label>
    <fieldset><legend>获准访问的站点</legend>${policy}<div class="client-choices ${pins?"pin-choices":""}">
     ${state.web.domains.map(d=>pins?pinChoice(d,item):scopeChoice(d,"web-host",item?.domains.includes(d))).join("")}
    </div></fieldset>
    <div class="two">
      <label>有效天数<input type="number" min="1" max="365" required id="web-days" value="${item?Math.max(1,Math.ceil((item.expires-now())/86400)):30}"></label>
      <label>总额度（MiB）<input type="number" min="0.0000009" max="1048576" step="any" required id="web-limit" value="${item?item.limit/1048576:100}"></label>
    </div>
    ${!item&&pins&&state.web.publicCA?'<label class="check"><input type="checkbox" id="mobile-ticket">生成两分钟有效的 Shadowrocket 单次导入地址</label><p class="quiet">持有该地址的人可先行下载你的专用配置，请只在本人手机和私密环境中使用。其余未勾选站点直连。</p>':""}
    <p class="quiet">从保存时重新计算有效期，已用额度保留。只允许精确主机名的 HTTPS 443。</p>`,item?"保存变更":"生成配置",async()=>{
     const domains=all("input[name=web-host]:checked").map(x=>x.value);
     if(!domains.length)throw Error("请至少选择一个站点");
     if(pins&&remoteVersion!==state.version)throw Error("配置已在其他会话更新。请刷新后重新核对出口和域名范围。");
     const r=await api("client/save",{version:state.version,target:targetOf($("web-position").value),name:$("web-name").value.trim(),id:item?.id||"",
       domains,...(pins?{pins:clientPins(item,domains)}:{}),...($("mobile-ticket")?.checked?{mobileHandoff:true}:{}),days:Number($("web-days").value),limit:Math.round(Number($("web-limit").value)*1048576)});
     if(!item)return showExports(r);
     await refresh();toast("应用授权已更新")
  });
  bindScope("web-position");
  if(pins)bindPins();
}
const profileFiles={curl:"curl.conf",mihomo:"mihomo.yaml",shadowrocket:"shadowrocket.conf"};
function feedMarkup(item,mobileDownload=false){
  const base=state.web.endpoint+"/profiles/"+item.id+"/";
  const link=f=>`<p class="secret">${html(base+profileFiles[f])}</p>`;
  const basic=`<p>更新地址需要这份配置对应的 HTTP Basic 凭据。单独的地址不能下载配置。</p>${link("curl")}`;
  if(state.web.publicCA!==true)return basic;
  return basic+link("mihomo")+`<p class="note warning"><strong>Shadowrocket · 手机自选试用</strong><br>
    仅获准的完整域名使用固定节点，其余流量直连（FINAL,DIRECT）。本配置不提供自动回退，也不保护整机流量。请先核对客户端全局路由和回退设置，再决定是否使用。</p>
    ${mobileDownload?button("download-shadowrocket","下载 shadowrocket.conf","import"):""}
    ${link("shadowrocket")}`;
}
function showFeed(item){
  dialog("订阅地址",feedMarkup(item)+`<p class="quiet">若客户端无法为订阅更新提供单独的 HTTP Basic 认证，请使用本地配置文件。切勿把管理密钥放入订阅地址。</p>`,"完成",async()=>{});
  $("cancel-dialog").hidden=true;
}
async function showExports(result){
  const formats=Object.keys(profileFiles).filter(f=>(f==="curl"||state.web.publicCA===true)&&
    typeof result.profiles?.[f]==="string"&&result.profiles[f].length);
  dialog("保存客户端配置",`<p class="note warning">凭据只在此时生成，文件包含完整访问密钥。请保存在本人专用目录，避免同步或公开分享。</p>
    <div class="flex">${formats.filter(f=>f!=="shadowrocket").map(f=>button("download-"+f,"下载 "+profileFiles[f],"import")).join("")}</div>
    ${!state.web.publicCA?'<p class="quiet">本地证书模式下，curl 需要在工作目录中放入经独立核验的 proxy-ca.pem。不会生成跳过证书校验的配置。</p>':""}
    ${result.mobile?.url?`<h3>Shadowrocket 单次导入</h3><p>在 ${time(result.mobile.expires)} 前只可领取一次。勿转发、截图或通过会预览链接的聊天软件中转。过期后应用密钥仍需单独管理。</p><p class="secret" id="mobile-transfer">${html(result.mobile.url)}</p>`:result.mobile===null?'<p>单次导入暂不可用，请下载本地配置。</p>':""}
    ${feedMarkup(result.client,formats.includes("shadowrocket"))}`,"完成",async()=>{});
  $("cancel-dialog").hidden=true;
  if($("mobile-transfer")){
    const remaining=Number.isSafeInteger(result.mobile.expires)?result.mobile.expires-now():0;
    result.mobile=null;
    transferLimit=Date.now()+Math.max(0,Math.min(119,remaining-1))*1000;
    guardTransfer();
  }
  for(const f of formats){
    $("download-"+f).onclick=()=>{
      const data=new Blob([result.profiles[f]],{type:"application/octet-stream"});
      const url=URL.createObjectURL(data),link=document.createElement("a");link.href=url;
      link.download="pathloom-"+profileFiles[f];document.body.append(link);link.click();link.remove();
      setTimeout(()=>URL.revokeObjectURL(url),5000);
    };
  }
  try{await refresh()}catch{toast("请先保存配置，稍后刷新。",true)}
  return false;
}
