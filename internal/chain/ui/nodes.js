"use strict";

const element = id => document.getElementById(id);
const list = selector => Array.from(document.querySelectorAll(selector));
const escapeHTML = value => String(value ?? "").replace(/[&<>"']/g, char => ({
  "&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"
})[char]);
const glyphs = {
  overview:"M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z",
  members:"M14 21v-2a5 5 0 0 0-5-5H7a5 5 0 0 0-5 5v2M12 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0M16 4a3.5 3.5 0 0 1 0 7m1 3a5 5 0 0 1 5 5v2",
  lan:"M9 3h6v6H9zM2 15h6v6H2zM16 15h6v6h-6zM12 9v3H5v3m7-3h7v3",
  policies:"M3 9h6v6H3zM15 3h6v6h-6zM15 15h6v6h-6zM9 12h1q2 0 2-2V8q0-2 2-2h1M9 12h1q2 0 2 2v2q0 2 2 2h1",
  credentials:"M14.5 14.5a6 6 0 1 0-5-5L3 16v5h5v-3h3v-3zM16 8h.01",
  subscriptions:"M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-2 2M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l2-2",
  upstreams:"M3 5h11v5H3zM3 14h11v5H3zM6 7.5h.2M6 16.5h.2M16 12h6m-3-3 3 3-3 3",
  direct:"M3 12a9 9 0 1 1 18 0 9 9 0 0 1-18 0M3 12h18M12 3q-8 9 0 18m0-18q8 9 0 18",
  deny:"M3 12a9 9 0 1 1 18 0 9 9 0 0 1-18 0M6 6l12 12",
  device:"M4 4h16v12H4zM12 16v4m-5 0h10",
  api:"m7 7-5 5 5 5m10-10 5 5-5 5M14 4l-4 16",
  activity:"M2 12h5l3-9 4 18 3-9h5",
  traffic:"M8 4v16m-5-5 5 5 5-5M16 20V4m-5 5 5-5 5 5",
  plus:"M12 5v14M5 12h14",
  close:"M5 5l14 14M5 19 19 5",
  up:"m5 15 7-7 7 7",
  down:"m5 9 7 7 7-7",
  move:"M7 7h.1m4.9 0h.1m4.9 0h.1M7 12h.1m4.9 0h.1m4.9 0h.1M7 17h.1m4.9 0h.1m4.9 0h.1",
  refresh:"M4 10a8 8 0 0 1 14-3.6L21 9m0-5v5h-5m4 5a8 8 0 0 1-14 3.6L3 15m0 5v-5h5",
  edit:"M4 20l4.5-1L20 7.5 16.5 4 5 15.5zM14 6.5l3.5 3.5",
  trash:"M4 6h16M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7",
  logout:"M9 4H4v16h5M10 12h11M16 7l5 5-5 5",
  language:"M3 5h11m-6-2v2m3 0q-1 8-8 12M5 9q2 4 6 6m1 6 5-13 5 13m-8-5h6",
  classic:"M13 4h7v7M10 14 20 4m-11 1H4v15h15v-5",
  shield:"M12 3l8 3v6c0 4.7-4 7.8-8 9-4-1.2-8-4.3-8-9V6l8-3zM8 12l2.6 2.6L16 9",
  copy:"M8 8h12v12H8zM15 4H4v11",
  back:"M10 4l-8 8 8 8M2 12h20",
  undo:"M9 5 3 11l6 6M3 11h11a6 6 0 0 1 6 6",
  download:"M3 15v5h18v-5M12 3v12m-5-5 5 5 5-5",
  upload:"M3 15v5h18v-5M12 15V3m-5 5 5-5 5 5",
  timer:"M20 14a8 8 0 1 1-16 0 8 8 0 1 1 16 0M10 2h4M12 10v4l3 2",
  check:"M4 12l5 5L20 6"
};
const icon = key => `<svg viewBox="0 0 24 24" class="icon" aria-hidden="true"><path d="${glyphs[key]}"/></svg>`;
const tile = key => `<span class="icon-tile ${key==="deny"?"":"tint"}">${icon(key)}</span>`;
const tag = (label,tone="") => `<span class="pill ${tone}">${escapeHTML(label)}</span>`;
function button(action,label,symbol="",classes="",id="",disabled=false){
  const key = id!=="" ? ` data-id="${escapeHTML(id)}"` : "";
  const content = label ? `<span>${escapeHTML(label)}</span>` : "";
  return `<button type="button" data-action="${action}"${key} class="${classes}"${disabled?" disabled":""}>${symbol?icon(symbol):""}${content}</button>`;
}
function iconButton(action,label,symbol,id="",disabled=false,classes="ghost icon-button"){
  const tip=escapeHTML(label);
  return `<button type="button" class="${classes}" data-action="${action}" data-id="${escapeHTML(id)}" aria-label="${tip}" title="${tip}"${disabled?" disabled":""}>${icon(symbol)}</button>`;
}
const options = (items,active) => items.map(([value,title]) =>
  `<option value="${escapeHTML(value)}"${value===active?" selected":""}>${escapeHTML(title)}</option>`).join("");
const field = (id,label,value="",attrs="") => `<label><span>${escapeHTML(label)}</span><input id="${id}" value="${escapeHTML(value)}" ${attrs}></label>`;
const dropdown = (id,label,items,value,attrs="") => `<label><span>${escapeHTML(label)}</span><select id="${id}" ${attrs}>${options(items,value)}</select></label>`;
const checkbox = (id,label,checked=false,attrs="") => `<label class="check"><input type="checkbox" id="${id}"${checked?" checked":""} ${attrs}><span>${escapeHTML(label)}</span></label>`;
const sub = text => `<small class="sub">${escapeHTML(text)}</small>`;
const note = (text,warn=false) => `<p class="notice${warn?" caution":""}">${escapeHTML(text)}</p>`;
const heading = (title,description="",tools="") => `<div class="pair heading"><div><h2>${escapeHTML(title)}</h2>${description?`<p class="quiet">${escapeHTML(description)}</p>`:""}</div>${tools}</div>`;
const identity = (symbol,name,info) => `<div class="identity">${tile(symbol)}<div><strong>${escapeHTML(name)}</strong>${sub(info)}</div></div>`;
const empty = (symbol,title,description,action="") => `<div class="empty">${tile(symbol)}<h3>${escapeHTML(title)}</h3><p class="quiet">${escapeHTML(description)}</p>${action}</div>`;

let language="en";
const translate=(english,chinese)=>language==="en"?english:chinese;
const locale=()=>language==="en"?"en-US":"zh-CN";
const dateTime=seconds=>seconds>0?new Date(seconds*1000).toLocaleString(locale(),{month:"short",day:"numeric",year:"numeric",hour:"2-digit",minute:"2-digit",hour12:false}):"—";
const bytes = size => {
  const units=["B","KiB","MiB","GiB","TiB","PiB"];
  let index=0;
  let count=size||0;
  while(count>=1024&&index<units.length-1){count/=1024;index++;}
  return `${count.toLocaleString(locale(),{maximumFractionDigits:2})} ${units[index]}`;
};
const pages=()=>isOwner()?({
  overview:translate("Overview","概览"),
  policies:translate("Policies","分流策略"),
  credentials:translate("Credentials","访问凭据"),
  upstreams:translate("Exits","网络出口"),
  subscriptions:translate("Delivery","配置交付"),
  ...(canManage()?{members:translate("Members","成员管理")}:{})
}):{assigned:translate("Assigned credentials","已分配凭据")};

let state=null;
let session=null;
let directory=null;
let enrollment=null;
const legacyHint=Symbol();
const isOwner=()=>session?.role==="owner";
const canManage=()=>isOwner()&&session.canManageAccess===true;
let info=null;
let section="overview";
let snapshotAt=0;
let pending=false;
let epoch=0;
let stale=false;
let draft=null;
let dragIndex=null;
let toastTimeout;
let idleTimeout;
let secretTimeout;
let secretUntil=0;
let modalHandler=null;
let graphObserver=null;
let graphFrame=0;
const downloads=new Set();
const now=()=>state?state.now+Math.floor((Date.now()-snapshotAt)/1000):0;
const byID=(items,id)=>items.find(item=>item.id===id);
function actions(){
  return [
    ["direct",translate("VPS direct","VPS 直出")],
    ...state.upstreams.map(entry=>[entry.id,entry.label]),
    ["deny",translate("Reject","拒绝")]
  ];
}
const exitName=key=>actions().find(([id])=>id===key)?.[1]||key;
const policyName=key=>byID(state.policies,key)?.name||translate("Missing policy","策略不存在");
const credentialName=key=>byID(state.credentials,key)?.name||translate("Removed credential","已删除的凭据");
const policyUsers=id=>state.credentials.filter(item=>item.policy===id);
const validExit=id=>id==="direct"||id==="deny"||state.upstreams.some(item=>item.id===id&&item.enabled&&item.configured);
const policyUses=(plan,id)=>plan.default===id||plan.rules.some(rule=>rule.action===id);
const boundExits=plan=>new Set([plan.default,...plan.rules.map(rule=>rule.action)]);

class Feedback extends Error {}
function serverError(message){
  if(language==="zh"){
    const translations=new Map([
      ["Invalid node settings or unsupported request","节点设置无效或操作不受支持。"],
      ["Item not found","未找到该项目，请刷新。"],
      ["Remove references before deleting this item","请先清除关联引用，包括策略的上一版。"],
      ["Set a valid default exit and use at most 128 rules","请选择有效的默认出口，最多添加 128 条规则。"],
      ["Choose a unique policy name","策略名称已存在，请选择其他名称。"],
      ["Choose a unique credential name","凭据名称已存在，请选择其他名称。"],
      ["Deployment endpoint changed. Review the assignment first","部署登记的地址已变化，请先核对该分配。"],
      ["Disable inherited exits instead","继承的出口仅支持停用。"],
      ["Select a future expiry or no expiry","请选择将来的到期时间，或留空。"],
      ["Quota must cover previously metered use","额度不能低于已计量的流量。"],
      ["A check is in progress","该出口正在检测。"],
      ["Use a public IPv4:port with source-IP authorization and acknowledge metadata exposure. Passwords require TLS","请填写公网 IPv4 地址和端口，并确认元数据风险。密码认证需要 TLS。"]
    ]);
    if(translations.has(message))return translations.get(message);
    const invalid=message.match(/^Invalid line (\d+)$/);
    if(invalid)return `第 ${invalid[1]} 行的格式不正确。`;
    const terminal=message.match(/^Line (\d+) follows MATCH$/);
    if(terminal)return `第 ${terminal[1]} 行出现在 MATCH 之后，请将默认动作放在最后。`;
    const rule=message.match(/^Check rule (\d+) for invalid destination/);
    if(rule)return `请检查第 ${rule[1]} 条规则的值、出口或与前面规则的重叠情况。`;
  }
  return message;
}
function toast(text,error=false){
  const target=element("toast");
  clearTimeout(toastTimeout);
  target.textContent=text;
  target.hidden=false;
  target.className=error?"error":"";
  toastTimeout=setTimeout(()=>{target.hidden=true;},error?6700:3300);
}
function feedback(error){
  const message=error instanceof Feedback?error.message:translate("Something went wrong. Refresh before retrying.","操作异常，请刷新核对后再试。");
  if(element("modal").open)element("dialog-error").textContent=message;
  else if(!element("signin").hidden)element("login-error").textContent=message;
  else if(!element("splash").hidden){
    element("message").textContent=message;
    element("retry").hidden=false;
  }else toast(message,true);
}
async function run(control,operation){
  if(pending||control?.disabled)return;
  pending=true;
  if(control)control.disabled=true;
  document.body.setAttribute("aria-busy","true");
  try{await operation();}
  catch(error){feedback(error);}
  finally{
    if(control?.isConnected)control.disabled=false;
    pending=false;
    document.body.removeAttribute("aria-busy");
    updateDraftActions();
  }
}
function markStale(){
  stale=true;
  element("stale").hidden=false;
  updateDraftActions();
}
function resetIdle(){
  clearTimeout(idleTimeout);
  idleTimeout=setTimeout(()=>{showLogin();},20*60*1000);
}
async function request(path,body){
  const current=epoch;
  const settings={method:body===undefined?"GET":"POST",cache:"no-store",credentials:"same-origin",mode:"same-origin",redirect:"error",referrerPolicy:"same-origin",headers:{}};
  if(body!==undefined){
    settings.headers["Content-Type"]="application/json";
    if(state)settings.headers["X-CSRF-Token"]=state.csrf;
    settings.body=JSON.stringify(body);
  }
  let result,response;
  try{
    response=await fetch("/api/"+path,{...settings,signal:AbortSignal.timeout(24000)});
    if(path==="session"&&[404,405].includes(response.status)&&(!session||session.legacy)&&info?.role==="hub"&&current===epoch){
      return legacyHint;
    }
    result=await response.json().catch(()=>null);
  }catch{
    if(state&&path!=="nodes/check"&&path!=="nodes/preview"&&path!=="nodes/parse"&&path!=="nodes/export")markStale();
    throw new Feedback(translate("No complete response. Refresh to check what changed. Nothing was retried.","未收到完整响应，请先刷新核对状态。系统没有重试。"));
  }
  if(current!==epoch)throw new Feedback(translate("Session ended.","会话已结束。"));
  if(response.status===401){
    if(path==="login")throw new Feedback(translate(
      `Check the key and authenticator for ${location.host}. Each code works once. Wait for a new code if you just signed in.`,
      `请使用 ${location.host} 对应的管理密钥和动态验证码。每个验证码只能使用一次。如已登录过，请使用下一个验证码。`));
    showLogin();
    throw new Feedback(translate("Sign in to continue.","请登录后继续。"));
  }
  if(!response.ok){
    if(response.status===409){
      markStale();
      throw new Feedback(translate("This revision changed. Review the latest version before saving.","版本已变化，请刷新核对最新状态后再保存。"));
    }
    if(response.status===429)throw new Feedback(translate("Too many requests. Wait before trying again.","请求过于频繁，请稍后重试。"));
    if(response.status===403){
      if(path==="session"||session&&!isOwner())showLogin();
      throw new Feedback(translate("Check the credential, exit status and access permissions.","请核对凭据、出口状态和访问权限。"));
    }
    if(response.status>=500)throw new Feedback(translate("The server could not finish this operation. Refresh to check its status.","服务器未能完成操作，请刷新核对状态。"));
    if(path.startsWith("access")||path==="session"||path==="login"||session&&!isOwner()){
      throw new Feedback(translate("Check your access and selections. Refresh if the list has changed.","请核对权限和选择。若列表有变化，请刷新后再试。"));
    }
    throw new Feedback(typeof result?.error==="string"?serverError(result.error):translate("Invalid request. Check the fields.","请求无效，请核对输入。"));
  }
  if(!result||typeof result!=="object"||Array.isArray(result)){
    if(state)markStale();
    throw new Feedback(translate("Invalid server response. Refresh before continuing.","服务器响应不完整，请刷新后再继续。"));
  }
  if(state&&!["session","nodes/summary"].includes(path))resetIdle();
  return result;
}
async function post(operation,data,readOnly=false){
  if(stale&&!readOnly)throw new Feedback(translate("Refresh before making changes.","请先刷新再更改配置。"));
  const result=await request("nodes/"+operation,{...data,version:state.version});
  if(result.ok!==true)throw new Feedback(translate("The server has not confirmed this operation.","服务器尚未确认该操作。"));
  return result;
}
function translateShell(){
  document.documentElement.lang=language==="en"?"en":"zh-CN";
  document.title=translate("Pathloom · Node manager","Pathloom · 节点管理");
  element("login-title").textContent=translate("Server sign in","登录服务器");
  element("login-host").textContent=location.host;
  element("pair-hint").textContent=info?.requireOTP===false?"":translate(
    "Use this server’s key and a fresh six-digit code from its authenticator entry.",
    "请使用本站的管理密钥和验证器中对应本站的六位动态码。");
  element("key-label").textContent=translate("Console key","控制台密钥");
  element("otp-label").textContent=translate("Authenticator code","动态验证码");
  element("login-submit").textContent=translate("Sign in","登录");
  element("retry").textContent=translate("Retry","重试");
  element("conflict").textContent=draft?translate("The server may have changed. Export your draft before refreshing.","服务器状态可能已更新。刷新前请保留草稿。"):
    translate("This view may be outdated. Refresh to check the latest permissions and status.","当前信息可能已过期，请刷新核对最新权限与状态。");
  element("reload").textContent=translate("Refresh","刷新");
  element("navigation").setAttribute("aria-label",translate("Server","服务器"));
  element("dismiss").innerHTML=icon("close");
  element("dismiss").setAttribute("aria-label",translate("Close","关闭"));
  for(const [id,title,symbol] of [["classic",translate("Classic console","传统控制台"),"classic"],["lan",translate("LAN consoles","局域网"),"lan"],["logout",translate("Sign out","退出登录"),"logout"]]){
    const target=element(id);
    if(id!=="logout"){
      target.hidden=!isOwner()||id==="lan"&&session.lanAvailable!==true;
      if(target.hidden){target.removeAttribute("href");target.replaceChildren();continue;}
      target.setAttribute("href","/"+id);
      target.title=title;
    }
    target.setAttribute("aria-label",title);
    target.innerHTML=icon(symbol)+`<span class="text">${title}</span>`+
      (id==="lan"?`<span class="compact-lan" aria-hidden="true">${translate("LAN","局域网")}</span>`:"");
  }
  for(const button of list('[data-action="language"]')){
    const target=translate("中文","English");
    button.lang=translate("zh-CN","en");
    button.setAttribute("aria-label",target);
    button.innerHTML=icon("language")+`<span class="text">${target}</span>`;
  }
}
function clearUI(){
  epoch++;
  clearTimeout(idleTimeout);
  idleTimeout=null;
  clearTimeout(toastTimeout);
  closeModal();
  for(const url of downloads)URL.revokeObjectURL(url);
  downloads.clear();
  graphObserver?.disconnect();
  clearDrag();
  state=null;
  session=null;
  directory=null;
  resetFilters();
  stale=false;
  draft=null;
  section="overview";
  element("toast").hidden=true;
  element("workspace").hidden=true;
  delete element("workspace").dataset.role;
  for(const id of ["classic","lan"]){
    element(id).hidden=true;
    element(id).removeAttribute("href");
    element(id).replaceChildren();
  }
  element("view").replaceChildren();
  element("navigation").replaceChildren();
  element("overline").replaceChildren();
  element("revision").replaceChildren();
  element("title").replaceChildren();
  element("dialog-title").replaceChildren();
  element("toast").replaceChildren();
  element("actions").replaceChildren();
  element("login").reset();
  element("login-error").textContent="";
  element("stale").hidden=true;
}
function showLogin(){
  clearUI();
  element("login-factor").hidden=info?.requireOTP===false;
  element("login-otp").required=!element("login-factor").hidden;
  element("splash").hidden=true;
  element("signin").hidden=false;
  element("login-key").focus();
}
const identifier=value=>typeof value==="string"&&value.length>0;
const revision=value=>Number.isSafeInteger(value)&&value>0;
const delegateRole=value=>value==="viewer"||value==="operator";
function invalidState(){
  if(state)showLogin();
  throw new Feedback(translate("The console could not verify this session. Sign in again.","无法验证控制台会话，请重新登录。"));
}
function checkSession(current){
  if(current===legacyHint)return;
  const owner=current.role==="owner"&&current.id==="owner";
  if(!identifier(current.csrf)||!identifier(current.name)||!identifier(current.id)||
     typeof current.canManageAccess!=="boolean"||(!owner&&!delegateRole(current.role))||
     (!owner&&current.id==="owner")||session&&(current.csrf!==session.csrf||current.id!==session.id||current.role!==session.role))invalidState();
}
async function sync(){
  const current=await request("session");
  checkSession(current);
  const legacy=current===legacyHint;
  const owner=legacy||current.role==="owner";
  const result=await request(owner?"nodes":"nodes/summary");
  if(!identifier(result.csrf)||!revision(result.version)||!Number.isFinite(result.now)||
      (!legacy&&current.csrf!==result.csrf)||legacy&&session&&session.csrf!==result.csrf)invalidState();
  if(owner){
    if(!identifier(result.endpoint)||typeof result.storageReady!=="boolean"||!result.direct)invalidState();
    for(const key of ["policies","credentials","subscriptions","upstreams","events"]){
      if(!Object.hasOwn(result,key))invalidState();
      if(result[key]===null)result[key]=[];
      if(!Array.isArray(result[key]))invalidState();
    }
    for(const item of result.policies)item.plan.rules??=[];
    state=result;
  }else{
    if(result.role!==current.role||!Array.isArray(result.credentials)||result.credentials.length>32)invalidState();
    const credentials=result.credentials.map(({id,name,kind,enabled,expires,quota,used,active})=>{
      if(!identifier(id)||!identifier(name)||!["api","device"].includes(kind)||typeof enabled!=="boolean")invalidState();
      return {id,name,kind,enabled,expires,quota,used,active};
    });
    state={csrf:result.csrf,version:result.version,now:result.now,credentials};
  }
  session=legacy?{legacy:true,id:"owner",role:"owner",csrf:result.csrf}:current;
  directory=null;
  if(!Object.hasOwn(pages(),section))section=isOwner()?"overview":"assigned";
  snapshotAt=Date.now();
  if(!idleTimeout||owner)resetIdle();
  stale=result.storageReady===false;
  element("stale").hidden=!stale;
  element("splash").hidden=true;
  element("signin").hidden=true;
  element("workspace").hidden=false;
}
async function start(){
  element("retry").hidden=true;
  element("message").textContent=translate("Connecting to this server…","正在连接服务器…");
  info=await request("info");
  if(info.role!=="hub")throw new Feedback(translate("Open the server console to manage nodes.","请从服务器控制台管理节点。"));
  try{await sync();}
  catch(error){
    if(!element("signin").hidden)return;
    throw error;
  }
  render();
}

let secret=null;
function conceal(){
  hideEnrollment();
  if(!secret)return;
  const holder=element("secret");
  if(!holder)return;
  holder.value="";
  holder.hidden=true;
  element("reveal").textContent=translate("Reveal","显示");
}
function closeModal(){
  clearTimeout(secretTimeout);
  secretUntil=0;
  hideEnrollment();
  if(enrollment)enrollment.key=enrollment.otp=enrollment.qr="";
  enrollment=null;
  if(secret)secret.content="";
  secret=null;
  modalHandler=null;
  const modal=element("modal");
  if(modal.open)modal.close();
  element("dialog-body").replaceChildren();
  element("dialog-actions").replaceChildren();
  element("dialog-error").textContent="";
}
function dialog(title,body,submit,handler,settings={}){
  closeModal();
  const modal=element("modal");
  modal.className=[settings.wider?"wider":"",settings.member?"member-dialog":""].filter(Boolean).join(" ");
  element("dialog-title").textContent=title;
  element("dialog-body").innerHTML=body;
  element("dialog-actions").innerHTML=(settings.extras||"")+
    button("dismiss",handler?translate("Cancel","取消"):translate("Done","完成"),"",handler?"ghost":"primary")+
    (handler?`<button id="confirm" type="submit" class="primary ${settings.danger?"danger":""}">${escapeHTML(submit)}</button>`:"");
  modalHandler=handler;
  modal.showModal();
  modal.scrollTop=0;
  if(settings.focus)element(settings.focus)?.focus();
}
function confirmAction(title,body,submit,handler,danger=true){
  dialog(title,`<p>${escapeHTML(body)}</p>`,submit,handler,{danger});
}
function discard(next){
  if(!dirty())return next();
  confirmAction(translate("Discard draft?","放弃草稿？"),translate("Leaving this editor will remove your unsaved changes.","离开编辑器将清除尚未保存的修改。"),translate("Discard","放弃"),()=>{
    closeModal();
    draft=null;
    return next();
  });
}
function download(content,name,isSecret=false){
  const file=/^[A-Za-z0-9][A-Za-z0-9_.-]{0,79}$/.test(name)?name:isSecret?"pathloom-client.conf":"pathloom-rules.txt";
  const blob=new Blob([content],{type:isSecret?"application/octet-stream":"text/plain;charset=utf-8"});
  const url=URL.createObjectURL(blob);
  downloads.add(url);
  const link=document.createElement("a");
  link.href=url;
  link.download=file;
  link.rel="noopener";
  document.body.append(link);
  try{link.click();}
  finally{
    link.remove();
    setTimeout(()=>{
      downloads.delete(url);
      URL.revokeObjectURL(url);
    },2000);
  }
}
function revealSecret(){
  if(!secret||secretUntil<=Date.now())return closeModal();
  const holder=element("secret");
  if(!holder.hidden)return conceal();
  holder.value=secret.content;
  holder.hidden=false;
  element("reveal").textContent=translate("Hide","隐藏");
  holder.focus();
  holder.select();
}
function offerSecret(content,filename,title,detail,once=false){
  if(!content)throw new Feedback(translate("Empty delivery. Check the server before retrying.","交付结果为空，请先核对服务端。"));
  dialog(title,`<p class="quiet">${escapeHTML(detail)}</p>
    ${note(translate("Anyone with this value may use the credential. Keep it private. This window clears in two minutes.","取得这段内容的人可能使用该凭据，请妥善保管。本窗口两分钟后清空。"),true)}
    <div class="tools start">${button("copy-secret",translate("Copy","复制"),"copy","primary")}
      ${filename?button("save-secret",translate("Download","下载"),"download"):""}
      <button type="button" id="reveal" data-action="reveal">${translate("Reveal","显示")}</button>
    </div>
    <textarea id="secret" aria-label="${translate("Sensitive content","敏感内容")}" spellcheck="false" readonly hidden></textarea>
    <p class="quiet" id="secret-status" role="status">${once?translate("Only the first download can succeed. Do not preview the link.","只能领取一次，请勿预览链接。"):""}</p>`,
    "",null,{wider:true});
  secret={content,filename};
  secretUntil=Date.now()+120000;
  secretTimeout=setTimeout(closeModal,120000);
}
async function copySecret(){
  if(!secret||secretUntil<=Date.now())return closeModal();
  const current=secret;
  const status=element("secret-status");
  try{
    await navigator.clipboard.writeText(current.content);
    if(current===secret)status.textContent=translate("Copied. Clear the clipboard when finished.","已复制。使用后请清理剪贴板。");
  }catch{
    if(current===secret){
      if(element("secret").hidden)revealSecret();
      status.textContent=translate("Clipboard unavailable. Select the value to copy it manually.","无法直接使用剪贴板，请手动复制。");
    }
  }
}
async function mutate(operation,data,after=()=>{},message=""){
  const result=await post(operation,data);
  closeModal();
  draft=null;
  after(result);
  try{
    await sync();
    render();
    if(message)toast(message);
  }catch(error){
    if(!state)throw error;
    markStale();
    throw new Feedback(translate("The change was saved. Refresh to load the current version.","修改已经保存，请刷新加载新版本。"));
  }
  return result;
}
const saved=()=>translate("Saved","已保存");
function statusOf(item){
  if(!item.enabled)return ["disabled",translate("Paused","已暂停"),""];
  if(item.expires&&item.expires<=now())return ["expired",translate("Expired","已到期"),"bad"];
  if(item.quota&&item.used>=item.quota)return ["quota",translate("Quota reached","额度已用尽"),"warn"];
  return ["ready",translate("Enabled","已启用"),"good"];
}
const eligible=item=>statusOf(item)[0]==="ready";
const exitStatus=record=>!record.configured?tag(translate("Unconfigured","未配置"),"warn"):!record.enabled?
  tag(translate("Disabled","已停用")):tag(translate("Enabled","已启用"),"good");
function checkResult(record){
  if(!record?.checked)return `<span class="quiet">${translate("Not checked","未检测")}</span>`;
  return `${record.healthy?tag(`${Number(record.latencyMs)||0} ms`,"good"):tag(translate("Failed","检测失败"),"bad")}${sub(dateTime(record.checked))}`;
}
const providerNames=()=>[["proxy-seller","Proxy-Seller"],["webshare","Webshare"],["oxylabs","Oxylabs ISP"],["generic",translate("Other provider","其他服务商")]];
function oxylabsPort(endpoint){
  const match=/^https:\/\/(?:d?isp)\.oxylabs\.io:([1-9][0-9]{3,4})$/.exec(endpoint);
  return !!match&&Number(match[1])>=8001&&Number(match[1])<=65535;
}
function editorProvider(item){
  return item?.provider==="generic"&&item.transport==="tls"&&oxylabsPort(item.endpoint)?"oxylabs":item?.provider||"proxy-seller";
}
const transportNames=()=>[["tls",translate("HTTPS proxy · TLS","HTTPS 代理 · TLS")],
  ["ip",translate("HTTP proxy · IP allowlist","HTTP 代理 · IP 授权")],["socks5",translate("SOCKS5 · IP allowlist","SOCKS5 · IP 授权")]];
const providerName=id=>providerNames().find(([value])=>value===id)?.[1]||id;
const transportName=id=>transportNames().find(([value])=>value===id)?.[1]||id;
const showExpiry=expires=>expires?dateTime(expires):translate("No expiry","长期有效");
const quantity=(count,one,many,zh)=>translate(`${count} ${count===1?one:many}`,`${count} ${zh}`);
const rulesCount=count=>quantity(count,"rule","rules","条规则");
const userCount=count=>quantity(count,"credential","credentials","份凭据");
function stat(label,symbol,value,hint){
  return `<section class="card stat"><div class="pair caption">${label}${icon(symbol)}</div><strong>${escapeHTML(value)}</strong><small>${escapeHTML(hint)}</small></section>`;
}
function overview(){
  const live=state.credentials.filter(eligible);
  const active=state.credentials.reduce((sum,item)=>sum+(item.active||0),0);
  const used=state.credentials.reduce((sum,item)=>sum+(item.used||0),0);
  const prompt=state.policies.length?state.credentials.length?"":"credential":"policy";
  const start=prompt==="policy"?
    empty("policies",translate("Create a routing policy","创建分流策略"),translate("Choose where a connection should go. You can share this policy across devices and API clients.","选择连接的出口。多台设备和 API 客户端可以共用这份策略。"),button("new-policy",translate("New policy","新建策略"),"plus","primary")):
    empty("credentials",translate("Issue your first credential","签发第一份凭据"),translate("Connect a device or a single API client with its own limits and expiry.","为设备或单个 API 客户端设置独立额度和有效期。"),button("new-credential",translate("Issue credential","签发凭据"),"plus","primary"));
  return `<div class="stats">
    ${stat(translate("Enabled credentials","有效凭据"),"credentials",`${live.length} / ${state.credentials.length}`,translate("Within quota and validity","在额度与有效期内"))}
    ${stat(translate("Active connections","活动连接"),"activity",active,translate("At last refresh","上次刷新时"))}
    ${stat(translate("Recorded usage","已计用量"),"traffic",bytes(used),translate("Current credentials","当前凭据合计"))}
  </div>
  ${prompt?`<div class="card">${start}</div>`:""}
  <section class="card">${heading(translate("Exit health","出口检测"),translate("A manual check tests one path. It never changes the active policy.","手动检测单条路径，不修改生效策略。"),
    button("to-upstreams",translate("Manage exits","管理出口"),"upstreams"))}${exitRows(true)}</section>
  ${state.policies.length?`<section class="card">${heading(translate("Routing policies","分流策略"),translate("Saved choices apply at the server.","服务端执行已保存的选择。"),button("to-policies",translate("View all","全部策略"),"policies"))}${policyRows(state.policies.slice(0,5),true)}</section>`:""}
  <section class="card">${heading(translate("Recent activity","最近活动"),translate("Times use your device’s local time zone.","时间按当前设备的本地时区显示。"))}
    ${state.events.length?`<div class="records">${state.events.slice().sort((left,right)=>right.at-left.at).slice(0,12).map(item=>
      `<div class="record event"><time>${dateTime(item.at)}</time><strong>${escapeHTML(item.action)}</strong><span class="code">${escapeHTML(item.target)}</span></div>`).join("")}</div>`:
    empty("activity",translate("No recorded activity","暂无活动"),translate("Changes will appear here.","操作记录将在这里显示。"))}
  </section>`;
}
function exitRows(compact=false){
  const check=(id,disabled=false)=>button("check",translate("Check","检测"),"timer","",id,disabled);
  return `<div class="records">
    <div class="record upstream ${compact?"compact":""}" data-exit="direct">
      ${identity("direct",exitName("direct"),translate("Server network","服务器网络"))}
      <div>${tag(translate("Built in","内置"),"blue")}${sub(translate("No upstream","不使用上游"))}</div>
      <div data-check="direct">${checkResult(state.direct)}</div>
      <div class="tools">${check("direct")}</div>
    </div>
    ${state.upstreams.map(item=>{
      const source=item.inherited?translate("From deployment","继承自部署"):item.overridden?translate("Local override","面板已覆盖"):translate("Custom","自行添加");
      return `<div class="record upstream ${compact?"compact":""}" data-exit="${escapeHTML(item.id)}">
        ${identity("upstreams",item.label,`${providerName(editorProvider(item))} · ${item.id}`)}
        <div>${exitStatus(item)}${sub(transportName(item.transport))}
          ${compact?"":sub(`${source}${item.authenticated?translate(" · Password set"," · 已设密码"):""}`)}</div>
        <div data-check="${escapeHTML(item.id)}">${checkResult(item)}</div>
        <div class="tools">${check(item.id,!item.enabled||!item.configured)}
          ${compact?"":button("edit-upstream",translate("Edit","编辑"),"","",item.id)+
            button("toggle-upstream",item.enabled?translate("Disable","停用"):translate("Enable","启用"),"","",item.id,!item.configured&&!item.enabled)+
            (item.inherited?"":iconButton("delete-upstream",item.overridden?translate("Restore deployment","恢复部署配置"):translate("Delete exit","删除出口"),item.overridden?"undo":"trash",item.id,false,"ghost icon-button danger"))}
        </div>
      </div>`;
    }).join("")}
  </div>`;
}
function upstreams(){
  return `<section class="card">${heading(translate("Available routes","可选出口"),translate("Latency measures a request from the server through the selected exit. Refresh to see the latest saved checks.","延迟为服务器经指定出口完成检测请求的用时。刷新可核对最近结果。"))}
    ${exitRows()}
  </section>
  ${note(translate("HTTPS verifies the proxy’s TLS certificate. HTTP and SOCKS5 with IP authorization expose destination metadata on the upstream link. A failed check does not switch exits.","HTTPS 验证代理端 TLS 证书。使用 IP 授权的 HTTP 和 SOCKS5 会使上游链路可见目的地址等元数据。检测失败不会切换出口。"),true)}`;
}
async function checkExit(id){
  const result=await post("check",{id},true);
  const item=id==="direct"?state.direct??={}:byID(state.upstreams,id);
  Object.assign(item,{checked:result.checked,latencyMs:result.latencyMs,healthy:result.healthy,result:result.result});
  for(const holder of list("[data-check]"))if(holder.dataset.check===id)holder.innerHTML=checkResult(item);
  toast(result.healthy?`${exitName(id)} · ${result.latencyMs} ms`:translate("Check failed. The selected path is unchanged.","检测失败，原路径没有改变。"),!result.healthy);
}

function editUpstream(item){
  const bound=item?state.policies.filter(policy=>policyUses(policy.plan,item.id)):[];
  const intro=item?.inherited?translate("Saving creates an override for this node service. The original deployment stays intact.","保存将在节点服务中覆盖继承值，原部署配置保持不变。"):translate("Enter the provider’s assigned endpoint and the authentication method it supports.","填写服务商分配的入口及其支持的认证方式。");
  const warning=bound.length?note(translate(`Updating this exit may interrupt connections for ${bound.length} policies.`,`更新可能中断 ${bound.length} 份关联策略的现有连接。`),true):"";
  const label=item?translate("Edit exit","编辑出口"):translate("Add exit","添加出口");
  dialog(label,`<p class="quiet">${intro}</p>${warning}
    <div class="grid">${field("upstream-label",translate("Display name","显示名称"),item?.label,'required maxlength="64"')}
      ${field("upstream-id",translate("Exit ID","出口 ID"),item?.id,`required maxlength="32" spellcheck="false" autocapitalize="none" pattern="[a-z][a-z0-9\\-]{0,31}" ${item?"readonly":""}`)}
    </div><div class="grid">
      ${dropdown("provider",translate("Provider","服务商"),providerNames(),editorProvider(item))}
      ${dropdown("transport",translate("Transport","传输方式"),transportNames(),item?.transport||"tls")}
    </div>
    ${field("endpoint",translate("Proxy endpoint","代理入口"),item?.endpoint,'required autocomplete="off" autocapitalize="none" spellcheck="false" maxlength="267"')}
    <div id="fixed-isp-hint" hidden>${note(translate("Use the assigned HTTPS host and fixed port from your Oxylabs proxy list. Port 8000 rotates. Leave both credential fields empty for IP authorization.","请使用 Oxylabs 列表中分配的 HTTPS 入口和固定端口。8000 会更换 IP。使用 IP 授权时，请将用户名与密码留空。"))}</div>
    <div class="stack" id="upstream-tls">
      <div class="grid">
        ${field("upstream-user",translate("Username (optional)","用户名（可选）"),"",'maxlength="256" autocomplete="off" autocapitalize="none" spellcheck="false"')}
        ${field("upstream-password",translate("Password","密码"),"",'type="password" maxlength="256" autocomplete="new-password"')}
      </div>
      ${item?.authenticated?note(translate("This exit uses a password. Re-enter both values to keep authentication enabled.","此出口需要密码。请重新输入用户名与密码以保留认证。"),true):""}
    </div>
    <div id="upstream-plain" class="stack" hidden>${note(translate("This connection to the proxy is unencrypted. Its network can see destination metadata. Authorize the server IP at the provider first.","服务器到该代理的连接未加密，其网络可看到目的地址等元数据。请先在服务商处授权服务器 IP。"),true)}
      ${checkbox("metadata",translate("I accept this exposure. No password will be sent.","我接受此风险，此段不发送密码。"))}</div>
    ${checkbox("upstream-enabled",translate("Enable this exit for bound policies","允许绑定策略使用此出口"),item?.enabled||false)}`,
    translate("Save exit","保存出口"),async()=>{
      const tls=element("transport").value==="tls";
      const username=tls?element("upstream-user").value:"";
      const password=tls?element("upstream-password").value:"";
      if(username.startsWith(" ")||username.endsWith(" ")||!!username!==!!password)throw new Feedback(translate("Enter both a username and a password, or leave both blank.","请同时填写用户名与密码，或同时留空。"));
      const endpoint=element("endpoint").value.trim();
      if(endpoint.includes("@")||endpoint.includes("?")||endpoint.includes("#"))throw new Feedback(translate("Put credentials in the separate fields. Remove account details, queries and fragments from the endpoint.","凭据请分开填写，入口中不能含账号、查询或片段。"));
      const selected=element("provider").value;
      const knownISP=/^https?:\/\/d?isp\.oxylabs\.io\.?(?:[:/]|$)/i.test(endpoint);
      if((selected==="oxylabs"||(selected==="generic"&&knownISP))&&(!tls||!oxylabsPort(endpoint))){
        throw new Feedback(translate("Enter the assigned HTTPS address on disp.oxylabs.io or isp.oxylabs.io with its fixed port. Port 8000 rotates.","请输入 disp.oxylabs.io 或 isp.oxylabs.io 的 HTTPS 地址及分配的固定端口。8000 会更换 IP。"));
      }
      const id=element("upstream-id").value.trim();
      if(!item&&(byID(state.upstreams,id)||["direct","deny","reject"].includes(id)))throw new Feedback(translate("Choose a unique exit ID.","请使用唯一的出口 ID。"));
      element("upstream-password").value="";
      await mutate("upstream",{id,label:element("upstream-label").value.trim(),provider:element("provider").value,
        transport:element("transport").value,endpoint,username,password,metadataAccepted:!tls&&element("metadata").checked,
        enabled:element("upstream-enabled").checked},()=>{},saved());
    },{wider:true,focus:"upstream-label"});
  function inputs(){
    const isp=element("provider").value==="oxylabs";
    const tlsOnly=element("provider").value==="generic"||isp;
    element("fixed-isp-hint").hidden=!isp;
    if(tlsOnly)element("transport").value="tls";
    for(const option of element("transport").options)option.disabled=tlsOnly&&option.value!=="tls";
    const tls=element("transport").value==="tls";
    element("endpoint").placeholder=isp?"https://disp.oxylabs.io:8001":tls?"https://proxy.example.com:443":"203.0.113.20:8080";
    element("upstream-tls").hidden=!tls;
    element("upstream-plain").hidden=tls;
    element("metadata").required=!tls;
    for(const field of ["upstream-user","upstream-password"]){
      element(field).disabled=!tls;
      element(field).required=tls&&!!item?.authenticated;
      if(!tls)element(field).value="";
    }
    element("metadata").checked=false;
  }
  element("transport").addEventListener("change",inputs);
  element("provider").addEventListener("change",inputs);
  element("endpoint").addEventListener("input",()=>{element("metadata").checked=false;});
  inputs();
}
function upstreamChange(item,remove=false){
  const enable=!item.enabled;
  const restore=remove&&item.overridden;
  const action=remove?restore?translate("Restore original","恢复原配置"):translate("Delete exit","删除出口"):enable?translate("Enable exit","启用出口"):translate("Disable exit","停用出口");
  const risk=item.transport!=="tls"?translate(" Source-IP authorization exposes the destination to the upstream network."," 采用 IP 授权时，上游链路可见目标信息。"):"";
  const change=remove?restore?translate("The original deployment will replace this override. Review it before enabling.","原部署将替换当前覆盖配置，启用前请核对。"):translate("Remove this custom endpoint from the server.","从服务器删除这个自定义入口。"):
    enable?translate("This makes the exit available to its existing policies.","已绑定的策略将可使用该出口。")+risk:translate("Connections using this exit may stop. The policy keeps its selection.","使用该出口的连接可能中断，策略保留原选择。");
  const scope=state.policies.filter(policy=>policyUses(policy.plan,item.id)).map(policy=>policy.name).join(" · ");
  confirmAction(`${action} · ${item.label}`,change+(scope?translate(` Referenced by ${scope}.`,` 关联策略为 ${scope}。`):""),action,
    ()=>mutate(remove?"delete-upstream":"toggle-upstream",remove?{id:item.id}:{id:item.id,enabled:enable},()=>{},saved()),remove||!enable);
}

function policyRows(items,compact=false){
  if(!items.length)return empty("policies",translate("No policies yet","暂无策略"),translate("Start with a default exit. Add more specific rules as you go.","先设默认出口，再按需要添加更具体的规则。"),button("new-policy",translate("New policy","新建策略"),"plus","primary"));
  return `<div class="records">${items.map(item=>{
    const plan=item.plan;
    const users=policyUsers(item.id);
    const unavailable=[...boundExits(plan)].filter(key=>!validExit(key));
    return `<div class="record route">
      ${identity("policies",item.name,rulesCount(plan.rules.length))}
      <div><span class="caption">${translate("Default exit","默认出口")}</span><div><strong>${escapeHTML(exitName(plan.default))}</strong></div>
        ${unavailable.length?tag(translate("Exit unavailable","出口不可用"),"warn"):""}</div>
      <div>${button("filter-policy",userCount(users.length),"","route-button",item.id)}</div>
      <div class="tools">${button("edit-policy",translate("Edit","编辑"),"edit","",item.id)}
        ${compact?"":iconButton("clone-policy",translate("Duplicate policy","复制策略"),"copy",item.id)+
          iconButton("delete-policy",translate("Delete policy","删除策略"),"trash",item.id,!!users.length,"ghost icon-button danger")}</div>
    </div>`;
  }).join("")}</div>`;
}
function policies(){
  return `<section class="card">${heading(translate("Server routing","服务器分流"),translate("Rules run in order. Changes apply to every credential linked to the policy.","按顺序匹配规则，修改会影响绑定该策略的所有凭据。"))}
    ${policyRows(state.policies)}</section>${note(translate("VPS direct sends traffic from this server. Choosing an upstream keeps that choice even if a check fails.","「VPS 直出」使用服务器自身公网出口。选用上游时，即使检测失败也保持所选路径。"))}`;
}
const kindNames=()=>[
  ["DOMAIN",translate("Exact domain","完整域名")],
  ["DOMAIN-SUFFIX",translate("Domain suffix","域名后缀")],
  ["IP-CIDR",translate("IPv4 network","IPv4 网段")],
  ["IP-CIDR6",translate("IPv6 network","IPv6 网段")]
];
const kindName=key=>kindNames().find(([id])=>id===key)?.[1]||key;
function planText(plan){
  const token=id=>id==="direct"?"DIRECT":id==="deny"?"REJECT":id;
  return [...plan.rules.map(rule=>`${rule.kind},${rule.value},${token(rule.action)}`),`MATCH,${token(plan.default)}`].join("\n");
}
function dirty(){
  if(!draft)return false;
  return !draft.id||draft.originalName!==draft.name||
    (draft.mode==="text"?draft.source:planText(draft.plan))!==draft.originalSource;
}
function editorStart(item,clone=false){
  const plan=item?structuredClone(item.plan):{rules:[],default:"deny"};
  const content=planText(plan);
  draft={id:clone?"":item?.id||"",name:clone?`${item.name} ${translate("copy","副本")}`:item?.name||"",
    originalName:item?.name||"",originalSource:content,plan,source:content,mode:"graph",
    focus:plan.rules.length?0:-1,preview:""};
  section="policies";
  render();
  if(!draft.id)element("policy-name").focus();
}
function choices(){
  return actions().map(([value,label])=>[value,`${label}${validExit(value)?"":translate(" (unavailable)","（不可用）")}`+(["direct","deny"].includes(value)?"":` · ${value}`)]);
}
function ruleDialog(index){
  const item=draft.plan.rules[index];
  const edit=!!item;
  dialog(edit?translate("Edit condition","编辑条件"):translate("Add condition","添加条件"),
    `${dropdown("rule-kind",translate("Match","匹配类型"),kindNames(),item?.kind||"DOMAIN")}
    ${field("rule-value",translate("Domain, URL or network","域名、网址或网段"),item?.value,'required maxlength="2048" autocomplete="off" autocapitalize="none" spellcheck="false"')}
    <p class="quiet" id="rule-help"></p>
    ${dropdown("rule-exit",translate("Destination","目标出口"),choices(),item?.action||draft.plan.default)}`,
    edit?translate("Apply to draft","更新草稿"):translate("Add to draft","加入草稿"),async()=>{
      const kind=element("rule-kind").value;
      const value=normalizedInput(element("rule-value").value,kind.startsWith("IP-"));
      if(/[,\r\n]/.test(value)||!value)throw new Feedback(translate("Enter one domain or network.","请填写一个域名或网段。"));
      const next=structuredClone(draft.plan);
      const selected=edit?index:next.rules.length;
      next.rules[selected]={kind,value,action:element("rule-exit").value};
      const parsed=await post("parse",{source:planText(next)},true);
      closeModal();
      draft.plan=parsed.plan;
      draft.plan.rules??=[];
      draft.focus=selected;
      redrawBoard();
    },{focus:"rule-value"});
  function update(){
    const kind=element("rule-kind").value;
    const network=kind.startsWith("IP-");
    element("rule-value").placeholder=network?kind==="IP-CIDR6"?"2001:db8::/32":"203.0.113.0/24":"docs.example.org";
    element("rule-help").textContent=network?translate("Use a network address and prefix length.","请输入网络地址和前缀长度。"):translate("Only the hostname is used. Paths and queries are discarded locally.","网址仅使用主机名，路径和查询会在本地移除。");
  }
  element("rule-kind").addEventListener("change",update);
  update();
}
function normalizedInput(input,network=false){
  const value=input.trim();
  if(network||!value.includes("://"))return value;
  try{
    const parsed=new URL(value);
    if(!["http:","https:"].includes(parsed.protocol)||parsed.username||parsed.password)throw new Error();
    return parsed.hostname.replace(/^\[|\]$/g,"");
  }catch{throw new Feedback(translate("Use a domain or HTTP(S) URL without account information.","请使用域名或不含账户信息的 HTTP(S) 网址。"));}
}
const selectedAction=()=>draft.focus===-1?draft.plan.default:draft.plan.rules[draft.focus].action;
function matchBlock(rule,index){
  const fallback=index===-1;
  const active=draft.focus===index;
  const label=fallback?translate("Everything else","其余连接"):rule.value;
  const type=fallback?translate("Default","默认"):kindName(rule.kind);
  const text=`${type} → ${exitName(rule.action)}`;
  const mini=(action,title,symbol,disabled=false)=>iconButton(action,title,symbol,index,disabled,"mini");
  return `<div class="block ${active?"selected":""}" draggable="true" data-source="${index}">
    <span class="num">${fallback?"∞":String(index+1).padStart(2,"0")}</span>
    <button class="block-main" type="button" data-action="select-condition" data-id="${index}" aria-pressed="${active}">
      <span class="block-title">${escapeHTML(label)}</span><span class="block-hint">${escapeHTML(text)}</span>
    </button>
    ${fallback?"":`<div class="tools">
      ${mini("move-up",translate("Move up","上移"),"up",index===0)}
      ${mini("move-down",translate("Move down","下移"),"down",index===draft.plan.rules.length-1)}
      ${mini("edit-rule",translate("Edit condition","编辑条件"),"edit")}
      ${iconButton("remove-rule",translate("Remove condition","移除条件"),"trash",index,false,"mini danger")}
    </div>`}
    <span class="port out"></span>
  </div>`;
}
function outletBlock([id,name]){
  const symbol=id==="direct"||id==="deny"?id:"upstreams";
  const selected=selectedAction()===id;
  const hint=id==="direct"?translate("This server","本机公网出口"):id==="deny"?translate("Do not forward","不转发"):
    `${id} · ${validExit(id)?translate("Upstream","服务商"):translate("Unavailable","不可用")}`;
  return `<button type="button" class="block ${selected?"connected":""}" data-action="connect-exit" data-id="${escapeHTML(id)}" aria-pressed="${selected}">
    <span class="port in"></span>${tile(symbol)}<span><span class="block-title">${escapeHTML(name)}</span>
    <span class="block-hint">${escapeHTML(hint)}</span></span></button>`;
}
function graph(){
  return `<div class="canvas" id="board">
    <svg aria-hidden="true" id="wires"></svg>
    <div class="canvas-column"><p class="caption">${translate("Match in order","按顺序匹配")}</p>
      ${draft.plan.rules.map(matchBlock).join("")}
      ${button("add-rule",translate("Add rule","添加规则"),"plus","add")}
      ${matchBlock({action:draft.plan.default},-1)}
    </div>
    <div class="canvas-column targets"><p class="caption">${translate("Choose an exit","选择出口")}</p>${actions().map(outletBlock).join("")}</div>
  </div>`;
}
function drawWires(){
  if(graphFrame)return;
  graphFrame=requestAnimationFrame(()=>{
    graphFrame=0;
    const svg=element("wires");
    if(!svg||!draft||draft.mode!=="graph")return;
    const origin=svg.getBoundingClientRect();
    if(!origin.width||!origin.height)return;
    const paths=[];
    const outlets=new Map(list("#board [data-action=connect-exit]").map(outlet=>[outlet.dataset.id,outlet.querySelector(".in").getBoundingClientRect()]));
    for(const block of list("#board [data-source]")){
      const index=Number(block.dataset.source);
      const key=index===-1?draft.plan.default:draft.plan.rules[index].action;
      const outlet=outlets.get(key);
      if(!outlet)continue;
      const pin=block.querySelector(".out").getBoundingClientRect();
      const start=pin.left+pin.width/2-origin.left;
      const top=pin.top+pin.height/2-origin.top;
      const end=outlet.left+outlet.width/2-origin.left;
      const bottom=outlet.top+outlet.height/2-origin.top;
      const middle=(start+end)/2;
      const path=document.createElementNS("http://www.w3.org/2000/svg","path");
      path.setAttribute("d",`M${start} ${top} C${middle} ${top},${middle} ${bottom},${end} ${bottom}`);
      if(key==="deny")path.classList.add("denied");
      if(index===draft.focus){path.classList.add("selected");paths.push(path);}
      else paths.unshift(path);
    }
    svg.replaceChildren(...paths);
  });
}
function observeGraph(){
  graphObserver?.disconnect();
  if(!element("board"))return;
  if(typeof ResizeObserver!=="undefined"){
    graphObserver=new ResizeObserver(drawWires);
    graphObserver.observe(element("board"));
  }
  drawWires();
}
function redrawBoard(resetPreview=true){
  if(resetPreview)element("preview-result").hidden=true;
  element("board").outerHTML=graph();
  observeGraph();
  updateDraftActions();
}
function connect(index,id){
  if(!actions().some(([key])=>key===id))return;
  if(index===-1)draft.plan.default=id;
  else draft.plan.rules[index].action=id;
  draft.focus=index;
  redrawBoard();
}
function reorder(from,to){
  if(from===to||from<0||to<0||from>=draft.plan.rules.length||to>=draft.plan.rules.length)return;
  const moved=draft.plan.rules.splice(from,1);
  draft.plan.rules.splice(to,0,moved[0]);
  draft.focus=to;
  redrawBoard();
}
function clearDrag(){
  dragIndex=null;
  for(const item of list("#board .drop"))item.classList.remove("drop");
}

function editor(){
  const source=draft.mode==="text";
  const item=byID(state.policies,draft.id);
  const linked=policyUsers(draft.id);
  const description=source?
    translate("Use one rule per line. End with MATCH. Only the rule list is imported, no scripts or remote includes.","每行填写一条规则，以 MATCH 结尾。只导入规则列表，不执行脚本或远程引用。"):
    translate("Select a condition and tap its exit, or drag it to an exit. Reorder conditions to change priority.","选中条件后点选出口，也可拖到出口。拖动或使用箭头调整匹配顺序。");
  return `<section class="card editor">
    <div class="toolbar">
      ${field("policy-name",translate("Policy name","策略名称"),draft.name,'required maxlength="64" autocomplete="off"')}
      <div class="panel-tabs">
        <button type="button" class="${!source?"active":""}" data-action="graph" aria-pressed="${!source}">${icon("policies")}${translate("Graph","节点图")}</button>
        <button type="button" class="${source?"active":""}" data-action="text" aria-pressed="${source}">${icon("api")}${translate("Rules","规则文本")}</button>
      </div>
    </div>
    ${source?`<div class="script">
      <label>${translate("Rule list","规则列表")}<textarea id="script" rows="9" spellcheck="false" class="code" autocorrect="off" autocapitalize="none" autocomplete="off">${escapeHTML(draft.source)}</textarea></label>
      <div class="stack">
        <small>${translate("Accepted syntax","接受的格式")} · DOMAIN / DOMAIN-SUFFIX / IP-CIDR / IP-CIDR6 / MATCH<br>
        ${translate("Actions","可选出口")} · ${escapeHTML(["DIRECT","REJECT",...state.upstreams.map(item=>item.id)].join(" / "))}</small>
        <code>DOMAIN,docs.example.org,DIRECT<br>DOMAIN-SUFFIX,example.com,REJECT<br>MATCH,REJECT</code>
        <small>${translate("Saving keeps normalized rules. Comments and file formatting are discarded.","保存后保留标准化规则，不保留注释和文件排版。")}</small>
      </div>
    </div>`:graph()}
    <div class="toolbar">
      <p id="inline-state">${description}</p>
      <div class="tools">
        ${button("import",translate("Import","导入"),"upload")}
        ${button("export-rules",translate("Export rules","导出规则"),"download")}
        ${source?button("validate",translate("Validate","检查"),"check"):""}
      </div>
    </div>
  </section>
  <section class="card">
    <form id="test-route" class="preview">
      ${field("test-host",translate("Preview a domain, URL or IP address","预览域名、网址或 IP 的规则匹配"),draft.preview,'placeholder="docs.example.org" required maxlength="2048" autocomplete="off" autocapitalize="none" spellcheck="false"')}
      <button type="submit">${icon("activity")}${translate("Preview","预览")}</button>
    </form>
    <p class="wire-hint sub">${translate("Matches the draft without opening a connection or looking up DNS. URLs are reduced to the host locally.","只按草稿匹配，不建立业务连接、不查 DNS。网址在本地转换为主机名。")}</p>
    <div class="notice" id="preview-result" role="status" hidden></div>
  </section>
  <div class="pair">
    <div><strong>${escapeHTML(translate("Linked credentials","关联凭据"))} · ${linked.length}</strong>
      ${sub(linked.length?linked.map(item=>item.name).join(" · "):translate("No credentials currently use this policy.","暂无凭据使用此策略。"))}</div>
    <div class="tools">
      ${item?.previous?button("undo",translate("Restore previous","恢复上版"),"undo","",item.id):""}
      ${button("to-policies",translate("Back to policies","返回策略列表"),"back","ghost")}
    </div>
  </div>`;
}
function updateDraftActions(){
  if(!draft)return;
  const save=element("actions").querySelector('[data-action="save-policy"]');
  if(save)save.disabled=stale||!dirty()||!draft.name.trim()||[...draft.name.trim()].length>64;
}
function parseFile(text){
  const lines=text.replace(/^\uFEFF/,"").split(/\r?\n/);
  const first=lines.find(line=>line.trim()&&!line.trim().startsWith("#"));
  if(!first)throw new Feedback(translate("The rules file is empty.","规则文件为空。"));
  if(!/^\s*rules\s*:\s*$/i.test(first)&&!/^\s*-\s+/.test(first))return text;
  const result=[];
  let header=false;
  for(const line of lines){
    const trimmed=line.trim();
    if(!trimmed||trimmed.startsWith("#"))continue;
    if(!header&&!result.length&&/^rules\s*:$/i.test(trimmed)){
      header=true;
      continue;
    }
    const match=trimmed.match(/^-\s+(?:'([^']+)'|"([^"\\]+)"|([^'"\[\]{}]+))$/);
    if(!match)throw new Feedback(translate("Import a plain list or a rules-only YAML block. Other sections are unsupported.","只接受纯文本规则或仅含 rules 的 YAML 列表，不支持其他配置段。"));
    result.push(match[1]||match[2]||match[3]);
  }
  return result.join("\n");
}
async function parseSource(source){
  if(new TextEncoder().encode(source).length>32768)throw new Feedback(translate("Rules must fit in 32 KiB.","规则内容不能超过 32 KiB。"));
  const {plan}=await post("parse",{source:parseFile(source)},true);
  plan.rules??=[];
  return plan;
}
async function currentPlan(){
  if(draft.mode==="text")return parseSource(draft.source);
  return parseSource(planText(draft.plan));
}
function importRules(){
  dialog(translate("Import rules","导入规则"),`
    <p class="quiet">${translate("Choose a UTF-8 rule list up to 32 KiB. Use DOMAIN, DOMAIN-SUFFIX, IP-CIDR, IP-CIDR6 and one final MATCH. A rules-only YAML list is supported.","选择不超过 32 KiB 的 UTF-8 文件。支持 DOMAIN、DOMAIN-SUFFIX、IP-CIDR、IP-CIDR6 和末行 MATCH，也可使用仅含 rules 的 YAML 列表。")}</p>
    <label>${translate("Rules file","规则文件")}<input type="file" id="rules-file" accept=".txt,.conf,.list,.rules,.yaml,.yml" required></label>
    ${note(translate("Only import rules. Do not select a full profile containing passwords. A successful import replaces this draft.","只导入规则，请勿选择含有密码的完整配置。导入成功后替换当前草稿。"),true)}`,
    translate("Validate and replace draft","校验并替换草稿"),async()=>{
      const file=element("rules-file").files[0];
      if(!file||file.size>32768)throw new Feedback(translate("Choose a file no larger than 32 KiB.","请选择不超过 32 KiB 的文件。"));
      let source;
      try{source=new TextDecoder("utf-8",{fatal:true}).decode(await file.arrayBuffer());}
      catch{throw new Feedback(translate("The file must use UTF-8.","文件必须使用 UTF-8 编码。"));}
      const plan=await parseSource(source);
      draft.plan=plan;
      draft.source=planText(plan);
      draft.focus=plan.rules.length?0:-1;
      closeModal();
      render();
      toast(translate("Imported into the draft. Save to apply.","已导入草稿，保存后才会生效。"));
    });
}
async function switchEditor(mode){
  if(draft.mode===mode)return;
  if(mode==="graph"){
    draft.plan=await currentPlan();
    draft.focus=draft.plan.rules.length?0:-1;
  }
  draft.source=planText(draft.plan);
  draft.mode=mode;
  render();
}
async function previewRoute(){
  const host=normalizedInput(element("test-host").value);
  if(!host||/[\s\\\/?#%@]/.test(host))throw new Feedback(translate("Use a domain, IP address or URL.","请输入域名、IP 地址或网址。"));
  const plan=await currentPlan();
  const result=await post("preview",{host,plan},true);
  const source=result.index?translate(`Rule ${result.index}`,`规则 ${result.index}`):translate("Default","默认");
  const available=validExit(result.action);
  const holder=element("preview-result");
  holder.classList.toggle("caution",!!result.needsAddress||!available);
  let description=`${source} → ${exitName(result.action)}`;
  if(result.needsAddress)description+=translate(". An earlier IP rule can change the result after DNS resolution.","。前面的 IP 规则可能在解析后改变匹配结果。");
  if(!available)description+=translate(". Exit unavailable. No alternate path selected.","。所选出口不可用，不自动改道。");
  holder.textContent=description;
  holder.hidden=false;
  if(draft.mode==="graph"){draft.focus=result.index?result.index-1:-1;redrawBoard(false);}
}
async function savePolicy(){
  const plan=await currentPlan();
  const users=policyUsers(draft.id);
  const invalid=[...boundExits(plan)].filter(id=>!validExit(id)).map(exitName);
  const persist=()=>mutate("policy",{id:draft.id,name:draft.name.trim(),plan},()=>{section="policies";},saved());
  if(!users.length&&!invalid.length)return persist();
  const scope=users.length?translate(`Saving may interrupt active connections for ${userCount(users.length)}. `,`保存可能中断 ${userCount(users.length)} 的活动连接。`):"";
  const inactive=invalid.length?translate(`Unavailable exits (${invalid.join(", ")}) may prevent matching connections. `,`出口不可用（${invalid.join("、")}），匹配的连接可能失败。`):"";
  confirmAction(translate("Publish policy?","发布策略？"),scope+inactive+translate("The server will enforce these changes.","服务器将执行这次修改。"),translate("Publish","发布"),persist,false);
}

let filterPolicy="";
let filterType="";
let search="";
function resetFilters(){
  filterPolicy="";
  filterType="";
  search="";
}
function localTimeValue(seconds){
  if(!seconds)return "";
  const time=new Date(seconds*1000);
  return new Date(time.getTime()-time.getTimezoneOffset()*60000).toISOString().slice(0,19);
}
function expiryInput(seconds){
  return `<label>${translate("Expires at (local time)","到期时间（本地时区）")}
    <input id="expires" type="datetime-local" step="1" value="${escapeHTML(localTimeValue(seconds))}">
    <small>${translate("Leave blank for no expiry.","留空表示长期有效。")}</small></label>`;
}
function readExpiry(){
  const typed=element("expires").value;
  if(!typed)return 0;
  const seconds=Math.floor(new Date(typed).getTime()/1000);
  if(!Number.isSafeInteger(seconds)||seconds<=now())throw new Feedback(translate("Choose an expiry in the future.","请选择将来的到期时间。"));
  return seconds;
}
function units(id,unit){
  const raw=Number(element(id).value);
  const value=Math.round(raw*unit);
  if(!Number.isSafeInteger(value)||value<0||(raw>0&&value===0))throw new Feedback(translate("Check the numeric limits.","请检查数值限制。"));
  return value;
}
const kinds=()=>[["device",translate("Device","设备")],["api",translate("API / MCP","API / MCP")]];
const kindTitle=key=>kinds().find(([value])=>value===key)?.[1]||key;
const deviceCredentials=()=>state.credentials.filter(item=>item.kind==="device"&&eligible(item));
function clientRows(){
  const keyword=search.trim().toLowerCase();
  const found=state.credentials.filter(item=>(!filterPolicy||item.policy===filterPolicy)&&(!filterType||item.kind===filterType)&&
    (!keyword||[item.name,item.id,policyName(item.policy)].some(value=>value.toLowerCase().includes(keyword))));
  if(!state.credentials.length)return empty("credentials",translate("No credentials yet","尚未签发凭据"),translate("Use separate credentials for each device or integration.","为不同设备和集成分别签发独立凭据。"),
    state.policies.length?button("new-credential",translate("Issue credential","签发凭据"),"plus","primary"):button("new-policy",translate("Create a policy first","先创建策略"),"plus","primary"));
  if(!found.length)return empty("credentials",translate("No matches","无结果"),translate("Try another name, policy or type.","请更换搜索词或筛选条件。"),button("clear-filter",translate("Clear filters","清空筛选")));
  return `<div class="records">${found.map(item=>{
    const [status,label,tone]=statusOf(item);
    const enabled=status==="ready";
    const used=bytes(item.used);
    const policy=policyName(item.policy);
    return `<div class="record credential" data-credential="${escapeHTML(item.id)}">
      <div class="identity">${tile(item.kind)}<div><strong>${escapeHTML(item.name)}</strong>
        ${sub(kindTitle(item.kind))}${button("edit-policy",policy,"","route-button",item.policy)}</div></div>
      <div>${tag(label,tone)}${sub(showExpiry(item.expires))}
        ${sub(translate(`${item.active||0} / ${item.concurrency} connections`,`${item.active||0} / ${item.concurrency} 条连接`))}</div>
      <div><strong>${used}</strong> <small>/ ${item.quota?bytes(item.quota):translate("unlimited","不限")}</small>
        ${item.quota?`<progress class="quota" max="${item.quota}" value="${Math.min(item.used||0,item.quota)}" aria-label="${translate("Quota used","已用额度")}"></progress>`:""}
        ${sub("↑ "+(item.rateUp?bytes(item.rateUp)+"/s":"∞")+" · ↓ "+(item.rateDown?bytes(item.rateDown)+"/s":"∞"))}
      </div>
      <div class="tools">
        ${button("edit-credential",translate("Edit","编辑"),"","",item.id)}
        ${button("export",item.kind==="device"?translate("Export","导出"):translate("Proxy URL","代理地址"),"","",item.id,!enabled)}
        ${button("toggle-credential",item.enabled?translate("Pause","暂停"):translate("Enable","启用"),"","",item.id)}
        ${iconButton("rotate",translate("Rotate secret","更换密钥"),"refresh",item.id)}
        ${iconButton("revoke",translate("Revoke credential","销毁凭据"),"trash",item.id,false,"ghost icon-button danger")}
      </div>
    </div>`;
  }).join("")}</div>`;
}
function clients(){
  const filters=state.credentials.length?`<div class="filters pair">
    <input type="search" name="query" id="query" class="list-search" value="${escapeHTML(search)}" placeholder="${translate("Find credentials","搜索凭据")}" aria-label="${translate("Find credentials","搜索凭据")}" autocomplete="off">
    <select id="filter-kind" aria-label="${translate("Type","类型")}">${options([["",translate("All types","全部类型")],...kinds()],filterType)}</select>
    <select id="filter-policy" aria-label="${translate("Policy","策略")}">${options([["",translate("All policies","全部策略")],...state.policies.map(item=>[item.id,item.name])],filterPolicy)}</select>
    ${button("clear-filter",translate("Clear","清空"),"","ghost")}
  </div>`:"";
  return `<section class="card stack">${filters}<div id="credentials">${clientRows()}</div></section>
    ${note(translate("Rate limits apply to the credential’s combined connections. Export a device profile or copy a single HTTPS proxy URL for an API or MCP client.","速率上限由同一凭据的连接共享。可导出设备配置，也可复制单条 HTTPS 代理地址用于 API 或 MCP 客户端。"))}`;
}
function editCredential(item){
  if(!state.policies.length)return editorStart();
  const mode=item?translate("Edit credential","编辑凭据"):translate("Issue credential","签发凭据");
  const limit=2**20;
  const assigned=item?.policy||filterPolicy||state.policies[0].id;
  const maxQuota=2**30;
  dialog(mode,`${item?`<div><strong class="code">${escapeHTML(item.id)}</strong>
    ${sub(`${translate("Created","签发于")} ${dateTime(item.created)} · ${translate("Last used","最近使用")} ${dateTime(item.lastSeen)}`)}
    ${sub(`${translate("Used","已使用")} ${bytes(item.used)}`)}</div>`:""}
    <div class="grid">${field("client-name",translate("Name","名称"),item?.name,'required maxlength="64" autocomplete="off"')}
      ${dropdown("client-kind",translate("Type","类型"),kinds(),item?.kind||"device",item?"disabled":"")}</div>
    ${dropdown("client-policy",translate("Routing policy","分流策略"),state.policies.map(policy=>[policy.id,policy.name]),assigned,"required")}
    <p id="client-help" class="quiet"></p>
    <div class="grid">
      ${field("quota",translate("Data quota (MiB)","累计流量额度（MiB）"),(item?.quota||0)/limit,`type="number" required min="0" step="any" max="${maxQuota}"`)}
      ${field("concurrency",translate("Concurrent connections","并发连接数"),item?.concurrency||64,'type="number" required min="1" step="1" max="256"')}
      ${field("rate-up",translate("Upload limit (KiB/s)","上传限速（KiB/s）"),(item?.rateUp||0)/1024,'type="number" required min="0" step="any" max="1048576"')}
      ${field("rate-down",translate("Download limit (KiB/s)","下载限速（KiB/s）"),(item?.rateDown||0)/1024,'type="number" required min="0" step="any" max="1048576"')}
    </div>
    <small>${translate("For quota and rate limits, 0 means unlimited. Editing a policy keeps prior usage.","流量、速率填写 0 表示不限。更改策略保留已用额度。")}</small>
    ${expiryInput(item?.expires)}
    ${checkbox("client-enabled",translate("Allow new connections","允许连接"),item?.enabled??true)}`,
    item?translate("Save changes","保存修改"):translate("Issue","签发"),async()=>{
      const quota=units("quota",limit);
      if(quota&&quota<(item?.used||0))throw new Feedback(translate("The quota is lower than the recorded usage.","额度小于当前已用流量。"));
      const input={id:item?.id||"",name:element("client-name").value.trim(),kind:element("client-kind").value,
        policy:element("client-policy").value,enabled:element("client-enabled").checked,
        expires:readExpiry(),quota,rateUp:units("rate-up",1024),rateDown:units("rate-down",1024),
        concurrency:Number(element("concurrency").value)};
      const response=await mutate("credential",input,()=>{
        section="credentials";
        resetFilters();
      },saved());
      const issued=byID(state.credentials,response.id);
      if(!item&&issued&&eligible(issued))issueSummary(issued);
    },{wider:true,focus:"client-name"});
  function help(){
    const active=byID(state.policies,element("client-policy").value);
    const kind=element("client-kind").value;
    const describe=kind==="api"?translate("One HTTPS CONNECT URL for a single integration.","单条 HTTPS CONNECT 地址，供独立集成使用。"):translate("Device profiles use Trojan over TLS. A single HTTPS proxy URL is also available.","设备节点使用 Trojan over TLS，也可单独导出 HTTPS 代理地址。");
    element("client-help").textContent=describe+" "+translate("Default exit","默认出口")+" · "+exitName(active.plan.default);
  }
  element("client-kind").addEventListener("change",help);
  element("client-policy").addEventListener("change",help);
  help();
}
function issueSummary(item){
  const device=item.kind==="device";
  dialog(item.name,`<div>${tag(translate("Ready for export","可以导出"),"good")}${sub(policyName(item.policy))}</div>
    <p class="quiet">${translate("The server created this credential. Select a format to retrieve its secret. Other credentials are unchanged.","凭据已生成。选定交付方式后才会取回密钥，其他凭据未改变。")}</p>
    <div class="tools start">${device?button("export",translate("Client profile","客户端配置"),"download","primary",item.id):""}
      ${button("proxy",translate("HTTPS proxy URL","HTTPS 代理地址"),"copy",device?"":"primary",item.id)}
      ${device?button("new-subscription",translate("Create link","生成链接"),"subscriptions","",item.id):""}
    </div>`,"",null);
}
function credentialChange(item,operation){
  const enable=!item.enabled;
  const text={
    "toggle-credential":enable?[translate("Enable","启用"),translate("Allow this credential to reconnect within its existing quota and expiry.","在原额度与有效期内允许这份凭据重新连接。")]:
      [translate("Pause","暂停"),translate("Connections for this credential will stop. You can re-enable it later.","该凭据的连接将停止，之后可以重新启用。")],
    rotate:[translate("Rotate secret","更换密钥"),translate("Existing exports will stop working. Deliver the new secret only to trusted clients.","原有导出将失效，请只向可信客户端交付新密钥。")],
    revoke:[translate("Revoke permanently","永久销毁"),translate("This removes the credential and invalidates its copies. This action cannot be undone.","移除凭据并使其所有副本失效。操作无法撤销。")]
  }[operation];
  const references=state.subscriptions.filter(link=>link.items.includes(item.id));
  const impact=!references.length?"":operation==="toggle-credential"?translate(` Linked deliveries (${references.length}) may be affected.`,` 可能影响 ${references.length} 份关联交付。`):
    translate(` All ${references.length} linked subscriptions will be removed, including multi-device links.`,` 将一并移除全部 ${references.length} 条关联订阅，包括多设备订阅。`);
  confirmAction(`${text[0]} · ${item.name}`,text[1]+impact,text[0],async()=>{
    const payload=operation==="toggle-credential"?{id:item.id,enabled:enable}:{id:item.id};
    await mutate(operation,payload,()=>{},saved());
    const updated=byID(state.credentials,item.id);
    if(operation==="rotate"&&updated&&eligible(updated))issueSummary(updated);
  },operation!=="toggle-credential"||!enable);
}

const deliveryFormats=()=>[
  ["mihomo","Clash Verge Rev · Mihomo"],
  ["shadowrocket","Shadowrocket"],
  ["nodes",translate("Nodes only · Base64","仅节点 · Base64")]
];
const displayFormat=format=>deliveryFormats().find(([key])=>format===key)?.[1]||format;
function subscriptions(){
  const active=deviceCredentials().length;
  return `<section class="card">${heading(translate("Subscription links","订阅与单次导入"),translate("Create a one-time link or allow ongoing updates for selected device profiles.","为所选设备生成一次性领取地址或持续更新的订阅。"))}
    ${state.subscriptions.length?`<div class="records">${state.subscriptions.map(item=>{
      const expired=item.expires&&item.expires<=now();
      return `<div class="record subscription" data-subscription="${escapeHTML(item.id)}">
        ${identity("subscriptions",item.name,displayFormat(item.format))}
        <div>${item.items.map(id=>`<div>${escapeHTML(credentialName(id))}</div>`).join("")}${sub(translate("Created ","创建于 ")+dateTime(item.created))}</div>
        <div>${expired?tag(translate("Expired","已到期"),"warn"):item.once?tag(translate("Single use","单次领取"),"blue"):tag(translate("Recurring","可持续更新"),"good")}${sub(showExpiry(item.expires))}</div>
        <div class="tools">${button("unsubscribe",translate("Revoke link","撤销链接"),"trash","danger",item.id)}</div>
      </div>`;
    }).join("")}</div>`:empty("subscriptions",translate("No delivery links","暂无交付链接"),active?translate("Only the recipient should have access to a subscription link.","仅向接收者提供订阅地址。"):translate("Issue an enabled device credential first.","请先签发并启用一份设备凭据。"),
      active?button("new-subscription",translate("Create link","生成链接"),"plus","primary"):button("new-credential",translate("Issue credential","签发凭据"),"plus","primary"))}
  </section>${note(translate("Revoking a link prevents future downloads. A profile already on a device keeps working until its credential is paused, rotated, expired or revoked.","撤销链接会停止后续下载。已下载的配置仍可使用，直至对应凭据暂停、换密钥、到期或撤销。"),true)}`;
}
function delivery(item,subscription=false,proxyOnly=false){
  const selected=!!item;
  const device=item?.kind!=="api";
  const proxy=proxyOnly||!device;
  const candidates=proxy?[item]:deviceCredentials();
  if(!candidates.length)throw new Feedback(translate("Issue a device credential before exporting.","请先签发设备凭据。"));
  const formats=subscription?deliveryFormats():[...deliveryFormats(),["proxy",translate("HTTPS proxy URL","HTTPS 代理地址")]];
  const title=subscription?translate("New delivery link","生成交付链接"):proxy?translate("Export proxy URL","导出代理地址"):translate("Export client profile","导出客户端配置");
  const choices=candidates.map(candidate=>`<label class="check"><input type="checkbox" name="items" value="${escapeHTML(candidate.id)}"${item?.id===candidate.id?" checked":""}>
    <span>${escapeHTML(candidate.name)}${sub(policyName(candidate.policy))}</span>${tag(kindTitle(candidate.kind))}</label>`).join("");
  dialog(title,`
    ${subscription?field("subscription-name",translate("Link name","链接名称"),item?.name||"",'required maxlength="64"'):""}
    ${dropdown("format",translate("Format","导出格式"),formats,proxy?"proxy":"mihomo",proxy?"disabled":"")}
    <p class="quiet" id="format-help"></p>
    <fieldset><legend id="recipient"></legend><div class="checklist">${choices}</div></fieldset>
    ${subscription?`${checkbox("once",translate("One download within two minutes","两分钟内限领一次"),true)}
      <div id="expires-box" hidden>${expiryInput(0)}</div>`:""}
    ${note(subscription?translate("This URL grants access to the selected secrets. It appears only once. Share it privately.","此地址可以领取所选凭据的密钥。链接仅显示一次，请私下交付。"):translate("This export contains working credentials. Keep it in a private folder.","导出的内容含有效凭据，请保存在私有目录。"),true)}`,
    subscription?translate("Create link","生成链接"):translate("Prepare export","生成导出"),async()=>{
      const format=element("format").value;
      const ids=list('#modal input[name="items"]:checked').map(input=>input.value);
      if(!ids.length||ids.length>32||format==="proxy"&&ids.length!==1)throw new Feedback(format==="proxy"?translate("Select exactly one credential.","请选择一份凭据。"):translate("Select between one and 32 credentials.","请选择 1 至 32 份凭据。"));
      if(!ids.every(id=>eligible(byID(state.credentials,id))))throw new Feedback(translate("This selection has expired. Refresh the server state.","所选凭据已到期，请刷新。"));
      if(subscription){
        const once=element("once").checked;
        const result=await post("subscription",{name:element("subscription-name").value.trim(),items:ids,format,expires:once?0:readExpiry(),once});
        const address=new URL(result.url);
        if(address.protocol!=="https:"||address.username||address.password)throw new Feedback(translate("Invalid delivery address. Refresh to review links.","交付地址异常，请刷新核对链接。"));
        section="subscriptions";
        offerSecret(result.url,"",translate("Private delivery link","私有交付链接"),
          translate("Copy this URL now. The server will not show it again. Revoking a link does not invalidate profiles already downloaded.","请现在复制链接，服务端不会再次显示。撤销链接不会使已下载的配置失效。"),once);
        try{await sync();render();}
        catch(error){
          if(!state)throw error;
          markStale();
          if(element("modal").open)element("dialog-error").textContent=translate("Link created. Close this window and refresh the list after copying.","链接已创建。复制后请关闭窗口并刷新列表。");
        }
      }else{
        const result=await post("export",{items:ids,format});
        offerSecret(result.content,result.filename||"pathloom-client.conf",
          format==="proxy"?translate("HTTPS proxy URL","HTTPS 代理地址"):displayFormat(format),
          format==="proxy"?translate("Use the complete value in the optional proxy field. Keep your API key separate.","将完整内容填入可选的 proxy 字段，并与 API 密钥分开保存。"):
            translate("The download includes the selected credentials. Only traffic sent to this server is covered.","下载文件包含所选凭据。仅交给这台服务器的流量由其管理。"));
      }
    },{wider:true,focus:subscription?"subscription-name":"format"});
  function explainFormat(){
    const format=element("format").value;
    const isURL=format==="proxy";
    const title=isURL?translate("One credential","选择一份凭据"):translate("Device credentials · up to 32","设备凭据 · 最多 32 份");
    element("recipient").textContent=title;
    const items=list('#modal input[name="items"]');
    for(const input of items)input.type=isURL?"radio":"checkbox";
    if(isURL&&selected){
      const input=items.find(entry=>entry.value===item.id);
      if(input)input.checked=true;
    }
    element("format-help").textContent=isURL?translate("Use an authenticated HTTPS CONNECT URL for a single client.","为单个客户端生成带认证的 HTTPS CONNECT 地址。"):format==="nodes"?
      translate("Only Trojan node URLs are included. The recipient’s own rules determine which traffic enters the service.","文件只包含 Trojan 节点地址，客户端原有规则决定哪些流量进入服务器。"):
      translate("A client profile uses the selected nodes. The server applies the policy associated with each credential.","使用所选节点生成配置。服务器独立执行每份凭据绑定的策略。");
  }
  element("format").addEventListener("change",explainFormat);
  explainFormat();
  if(subscription)element("once").addEventListener("change",()=>{
    element("expires-box").hidden=element("once").checked;
    element("expires").disabled=element("once").checked;
  });
}
function unsubscribe(item){
  confirmAction(translate("Revoke link","撤销链接"),translate(`Stop new downloads from “${item.name}”? Previously downloaded credentials will remain valid.`,`停止通过「${item.name}」下载配置？之前下载的凭据仍有效。`),
    translate("Revoke link","撤销链接"),()=>mutate("unsubscribe",{id:item.id},()=>{},saved()));
}


const roleName=role=>role==="viewer"?translate("Viewer","只读成员"):
  role==="operator"?translate("Operator","操作员"):translate("Owner","所有者");
const roleDetail=role=>role==="viewer"?
  translate("Can view status, usage, active connections and expiry for assigned credentials.",
    "可以查看已分配凭据的状态、用量、活动连接数和到期时间。"):
  translate("Can also pause and resume assigned credentials for everyone who uses them.",
    "还可以暂停和恢复已分配的凭据，影响所有使用这些凭据的人。");

function assigned(){
  const operator=session.role==="operator";
  const rows=state.credentials.map(item=>{
    const [,label,tone]=statusOf(item);
    const used=bytes(item.used);
    const limit=item.quota?bytes(item.quota):translate("Unlimited","不限");
    const change=item.enabled?translate("Pause","暂停"):translate("Resume","恢复");
    return `<article class="record assigned-row">
      ${identity(item.kind,item.name,kindTitle(item.kind))}
      <div>${tag(label,tone)}${sub(showExpiry(item.expires))}</div>
      <div><strong>${used}</strong> <small>/ ${limit}</small>
        ${sub(translate(`${item.active||0} active connections`,`${item.active||0} 条活动连接`))}</div>
      ${operator?`<div class="tools">${button("toggle-assigned",change,"",item.enabled?"":"primary",item.id,stale)}</div>`:""}
    </article>`;
  }).join("");
  return `<section class="card">
    ${heading(session.name,roleDetail(session.role),tag(roleName(session.role),"blue"))}
    ${rows?`<div class="records">${rows}</div>`:empty("credentials",translate("No current assignments","暂无有效分配"),
      translate("Ask the owner to review your assignments.","请联系所有者核对分配。"))}
    </section>`;
}
function toggleAssigned(id){
  const item=byID(state.credentials,id);
  if(session.role!=="operator"||!item||stale)return;
  const enabled=!item.enabled;
  const title=enabled?translate("Resume credential?","恢复凭据？"):translate("Pause credential?","暂停凭据？");
  const text=enabled?
    translate(`Resume “${item.name}” for all its users? Quota and expiry still apply.`,`为所有使用者恢复「${item.name}」？原额度和到期限制仍然生效。`):
    translate(`Pause “${item.name}” for all its users? This can interrupt their connections.`,`为所有使用者暂停「${item.name}」？这可能中断他们的连接。`);
  confirmAction(title,text,enabled?translate("Resume","恢复"):translate("Pause","暂停"),async()=>{
    if(session?.role!=="operator"||byID(state.credentials,id)!==item)return;
    const result=await post("toggle-credential",{id,enabled});
    if(result.id!==id){markStale();throw new Feedback(translate("Refresh to verify this change.","请刷新核对操作结果。"));}
    closeModal();
    await sync();
    render();
    toast(saved());
  },!enabled);
}

async function loadDirectory(){
  if(!canManage())return;
  const data=await request("access");
  const invalid=()=>{throw new Feedback(translate("Cannot verify the member list. Refresh before editing.","无法验证成员列表，请刷新后再编辑。"));};
  if(!revision(data.version)||!Array.isArray(data.members)||data.members.length>64)invalid();
  const members=data.members.map(({id,name,role,items,created})=>{
    if(!identifier(id)||!identifier(name)||!delegateRole(role)||!Number.isSafeInteger(created)||
       !Array.isArray(items)||!items.length||items.length>32||!items.every(identifier)||new Set(items).size!==items.length)invalid();
    return {id,name,role,items,created};
  });
  if(new Set(members.map(m=>m.id)).size!==members.length)invalid();
  directory={version:data.version,members};
}
function members(){
  if(!directory)return `<div class="card">${note(translate("Refresh to load members.","请刷新以加载成员。"),true)}</div>`;
  const count=directory.members.length;
  const rows=directory.members.map(m=>{
    const listed=m.items.map(id=>byID(state.credentials,id)).filter(Boolean);
    const missing=m.items.length-listed.length;
    return `<article class="record member-row">
      ${identity("members",m.name,translate(`Added ${dateTime(m.created)}`,`添加于 ${dateTime(m.created)}`))}
      <div>${tag(roleName(m.role),m.role==="operator"?"blue":"")}</div>
      <details class="assignments"><summary>${escapeHTML(userCount(listed.length))}</summary>
        <ul>${listed.map(item=>`<li>${escapeHTML(item.name)} ${sub(kindTitle(item.kind))}</li>`).join("")}</ul>
        ${missing?sub(translate(`${missing} removed`,`${missing} 份已删除`)):""}
      </details>
      <div class="tools">${button("edit-member",translate("Edit","编辑"),"edit","",m.id,stale||!state.credentials.length)}
        ${button("revoke-member",translate("Revoke","撤销"),"trash","danger",m.id,stale)}</div>
    </article>`;
  }).join("");
  const canIssue=!!state.credentials.length;
  const helper=canIssue?translate("Choose a member’s role and exactly which credentials they can see.","为每位成员指定角色，并明确选择可查看的凭据。"):
    translate("Issue a credential before adding your first member.","先签发凭据，再为成员分配访问权限。");
  return `<section class="card">
    ${heading(translate("Console access","控制台权限"),translate(
      "Members sign in with their own key and authenticator. They cannot export secrets, edit policies or manage other members.",
      "成员使用自己的密钥和动态验证码登录，不能导出秘密、编辑策略或管理其他成员。"),tag(`${count} / 64`))}
    ${rows?`<div class="records">${rows}</div>`:empty("members",translate("Only you have access","目前只有你能访问"),helper,
      canIssue?"":button("to-credentials",translate("Go to credentials","查看凭据"),"credentials"))}
    ${count===64?note(translate("The member limit is 64. Revoke unused access before adding someone.","最多可有 64 名成员，新增前请先撤销不再需要的权限。")):""}
  </section>
  <section class="grid">${["viewer","operator"].map(role=>`<div class="card">${heading(roleName(role),roleDetail(role))}</div>`).join("")}</section>`;
}

function updateMemberForm(){
  const panel=element("assignment-list");
  if(!panel)return;
  const boxes=list("#assignment-list input[type=checkbox]");
  const selected=boxes.filter(box=>box.checked).length;
  const query=element("member-query").value.trim().toLowerCase();
  let matches=0;
  for(const box of boxes){
    const label=box.closest("label");
    label.hidden=!label.textContent.toLowerCase().includes(query);
    if(!label.hidden)matches++;
    box.disabled=!box.checked&&selected>=32;
  }
  element("nothing-matched").hidden=matches!==0;
  element("assignment-count").textContent=translate(`${selected} of 32 selected`,`已选 ${selected} / 32`);
  element("role-detail").textContent=roleDetail(element("member-role").value);
}
function editMember(m){
  if(!canManage()||!directory||stale||!state.credentials.length)return;
  const known=new Set(state.credentials.map(entry=>entry.id));
  const removed=m?.items.some(id=>!known.has(id));
  const roles=["viewer","operator"].map(role=>[role,roleName(role)]);
  const rows=state.credentials.map(c=>{
    const [,status]=statusOf(c);
    return `<label class="check"><input type="checkbox" name="assignment" value="${escapeHTML(c.id)}"${m?.items.includes(c.id)?" checked":""}>
      <span>${escapeHTML(c.name)}${sub(kindTitle(c.kind)+" · "+status)}</span></label>`;
  }).join("");
  dialog(m?translate("Edit member","编辑成员"):translate("Add member","添加成员"),
    `<div class="grid">
      ${field("member-name",translate("Member name","成员名称"),m?.name||"",'required maxlength="128" autocapitalize="none" spellcheck="false"')}
      ${dropdown("member-role",translate("Role","角色"),roles,m?.role||"viewer")}
    </div>
    <p id="role-detail" class="notice"></p>
    <fieldset class="stack assignment-picker">
      <legend>${translate("Assign 1–32 credentials","分配 1 至 32 份凭据")}</legend>
      <input type="search" id="member-query" aria-label="${translate("Filter credentials","筛选凭据")}" placeholder="${translate("Filter by name or type","按名称或类型筛选")}">
      <div class="checklist" id="assignment-list">${rows}<p class="quiet" id="nothing-matched" hidden>${translate("No matches","无匹配结果")}</p></div>
      <small id="assignment-count" role="status"></small>
    </fieldset>
    ${removed?note(translate("Assignments to deleted credentials will be removed on save.","保存后会清除已删除凭据的分配记录。"),true):""}
    ${m?note(translate("Saving signs this member out. Their existing sign-in key stays valid.","保存后该成员需要重新登录，原登录密钥仍有效。")):""}`,
    m?translate("Save changes","保存更改"):translate("Create member","创建成员"),async()=>{
      const name=element("member-name").value;
      const role=element("member-role").value;
      const items=list("#assignment-list input:checked").map(input=>input.value);
      if(!name.trim()||name.trim()!==name||Array.from(name).length>64||/[\p{Cc}\p{Cf}]/u.test(name)){
        throw new Feedback(translate("Use 1–64 characters, without leading or trailing spaces or control characters.","名称须为 1 至 64 个字符，不能包含控制字符或首尾空格。"));
      }
      if(name.toLowerCase()==="owner"||directory.members.some(other=>other.id!==m?.id&&other.name.toLowerCase()===name.toLowerCase())){
        throw new Feedback(translate("Choose a unique name. Owner is reserved.","名称须唯一，Owner 为保留名称。"));
      }
      if(!delegateRole(role)||!items.length||items.length>32||!items.every(id=>known.has(id))||new Set(items).size!==items.length){
        throw new Feedback(translate("Select 1–32 credentials and a role.","请选择角色及 1 至 32 份凭据。"));
      }
      await changeAccess(m?"update":"create",{...(m?{id:m.id}:{}),name,role,items});
    },{focus:"member-name",wider:true,member:true});
  updateMemberForm();
}
function revokeMember(m){
  if(!m||!canManage()||stale)return;
  confirmAction(translate("Revoke console access?","撤销控制台访问权限？"),
    translate(`Sign out ${m.name} and permanently remove their console login? The assigned credentials will keep their current status.`,
      `退出「${m.name}」的会话并永久删除其控制台登录权限？已分配凭据的状态保持不变。`),
    translate("Revoke access","撤销权限"),()=>changeAccess("revoke",{id:m.id}));
}
async function changeAccess(operation,data){
  if(!canManage()||!directory||stale)throw new Feedback(translate("Refresh before editing access.","请先刷新再修改权限。"));
  const version=directory.version;
  const result=await request("access/"+operation,{version,...data});
  if(result.ok!==true||result.version!==version+1||!identifier(result.id)||data.id&&result.id!==data.id){
    markStale();
    throw new Feedback(translate("Refresh to verify the member list before retrying.","请先刷新核对成员列表，避免重复操作。"));
  }
  closeModal();
  directory=null;
  if(operation==="create")offerEnrollment(result,data.name);
  try{
    await loadDirectory();
    render();
    if(operation!=="create")toast(saved());
  }catch(error){
    if(!state)throw error;
    markStale();
    render();
    throw new Feedback(translate("Change saved. Refresh to verify the member list.","已保存，请刷新核对成员列表。"));
  }
}


function hideEnrollment(){
  if(!enrollment)return;
  enrollment.visible="";
  for(const id of ["key","otp"]){
    const output=element("enroll-"+id);
    if(output){output.textContent="";output.hidden=true;}
    const reveal=element("reveal-"+id);
    if(reveal)reveal.textContent=translate("Reveal","显示");
  }
  const canvas=element("enroll-qr");
  if(canvas){
    canvas.hidden=true;
    canvas.width=canvas.height=1;
  }
}
function offerEnrollment(result,name){
  if(!identifier(result.key)||!identifier(result.otp)||!/^[A-Z2-7]{16,128}$/.test(result.otp)||
     typeof result.qr!=="string"||result.qr.length>524288||!/^data:image\/png;base64,iVBORw0KGgo[A-Za-z0-9+/]*={0,2}$/.test(result.qr)){
    markStale();
    throw new Feedback(translate("Incomplete enrollment. Refresh, revoke this member and create a new login.",
      "开通资料不完整。请刷新，撤销该成员后重新创建登录信息。"));
  }
  const part=(id,title,detail)=>`<section class="enroll-part">
    <div class="pair"><h3>${escapeHTML(title)}</h3>
      <div class="tools">
        <button type="button" id="reveal-${id}" data-action="show-enrollment" data-id="${id}">${translate("Reveal","显示")}</button>
        ${button("copy-enrollment",translate("Copy","复制"),"copy","",id)}
      </div>
    </div>
    <p class="quiet">${escapeHTML(detail)}</p>
    ${id==="otp"?`<canvas id="enroll-qr" hidden role="img" aria-label="${translate("Authenticator QR code","验证器二维码")}"></canvas>`:""}
    <code id="enroll-${id}" hidden translate="no" spellcheck="false"></code>
  </section>`;
  dialog(translate("Set up member sign-in","设置成员登录"),
    `<p>${escapeHTML(name)} · ${escapeHTML(location.host)}</p>
     ${note(translate("Available here for two minutes only. Share the two factors separately using trusted channels. If lost, revoke this login and create a new one.",
       "仅在此窗口保留两分钟。请通过不同的可信渠道分别交付两项信息。如有遗失，请撤销并重新创建。"),true)}
     ${part("key",translate("1. Console key","1. 控制台密钥"),translate("The member uses this key when signing in.","成员登录时使用此密钥。"))}
     ${part("otp",translate("2. Authenticator setup","2. 设置验证器"),translate("Scan the code or enter the setup secret in an authenticator. Use its six-digit code at sign-in.",
       "在验证器中扫描二维码或输入设置密钥。登录时使用验证器生成的六位动态码。"))}
     <p class="quiet" id="enroll-feedback" role="status"></p>`,"",null,{wider:true,member:true});
  enrollment={key:result.key,otp:result.otp,qr:result.qr,visible:""};
  secretUntil=Date.now()+120000;
  secretTimeout=setTimeout(closeModal,120000);
}
function currentEnrollment(id){
  if(!enrollment||!["key","otp"].includes(id)||!canManage())return null;
  if(Date.now()>=secretUntil){closeModal();return null;}
  return enrollment;
}
async function revealEnrollment(id){
  const item=currentEnrollment(id);
  if(!item)return;
  const already=item.visible===id;
  hideEnrollment();
  if(already||document.hidden)return;
  item.visible=id;
  const output=element("enroll-"+id);
  output.textContent=item[id];
  output.hidden=false;
  element("reveal-"+id).textContent=translate("Hide","隐藏");
  if(id!=="otp")return;
  // Keep the seed and QR out of link, image and document URLs.
  let image;
  try{
    const raw=atob(item.qr.split(",")[1]);
    const bytes=Uint8Array.from(raw,c=>c.charCodeAt(0));
    image=await createImageBitmap(new Blob([bytes],{type:"image/png"}));
    if(enrollment!==item||item.visible!==id||document.hidden||Date.now()>=secretUntil)return;
    const canvas=element("enroll-qr");
    canvas.width=image.width;
    canvas.height=image.height;
    canvas.getContext("2d").drawImage(image,0,0);
    canvas.hidden=false;
  }catch{
    if(enrollment===item&&item.visible===id)element("enroll-feedback").textContent=translate(
      "QR preview unavailable. Enter the setup secret manually.","无法显示二维码，请手动输入验证器设置密钥。");
  }finally{image?.close();}
}
async function copyEnrollment(id){
  const item=currentEnrollment(id);
  if(!item||document.hidden)return;
  try{
    await navigator.clipboard.writeText(item[id]);
    if(item===enrollment)element("enroll-feedback").textContent=translate("Copied. Clear your clipboard after delivery.","已复制，交付后请清理剪贴板。");
  }catch{
    if(item!==enrollment)return;
    if(item.visible!==id)await revealEnrollment(id);
    if(item===enrollment)element("enroll-feedback").textContent=translate("Select the displayed value to copy it manually.","请选中显示的内容手动复制。");
  }
}

function headerButtons(){
  const refresh=iconButton("refresh",translate("Refresh","刷新"),"refresh","",false,"icon-button");
  if(!isOwner())return refresh;
  if(section==="members")return refresh+button("new-member",translate("Add member","添加成员"),"plus","primary","",
    stale||!directory||!state.credentials.length||directory.members.length>=64);
  if(draft)return [
    iconButton("to-policies",translate("Back to policies","返回策略列表"),"back","",false,"icon-button"),
    button("save-policy",translate("Save policy","保存策略"),"check","primary")
  ].join("");
  const create=button("new-credential",translate("Issue credential","签发凭据"),"plus","primary");
  const newPolicy=button("new-policy",translate("New policy","新建策略"),"plus","primary");
  const exportButton=button("export",translate("Export","导出"),"download","","",!deviceCredentials().length);
  const primary={
    overview:state.policies.length?create:newPolicy,
    policies:newPolicy,
    credentials:state.policies.length?exportButton+create:newPolicy,
    upstreams:button("new-upstream",translate("Add exit","添加出口"),"plus","primary"),
    subscriptions:exportButton+button("new-subscription",translate("Create link","生成链接"),"plus","primary","",!deviceCredentials().length)
  };
  return refresh+primary[section];
}
function render(){
  graphObserver?.disconnect();
  translateShell();
  element("workspace").dataset.role=session.role;
  element("navigation").hidden=!isOwner();
  element("navigation").classList.toggle("with-members",canManage());
  if(state.storageReady===false)element("conflict").textContent=translate("Secure storage is unavailable. Check the server before making changes.","安全存储不可用，请先核对服务器。");
  const headings=pages();
  element("navigation").innerHTML=!isOwner()?"":Object.entries(headings).map(([key,title])=>{
    const count=key==="members"?directory?.members.length:state[key]?.length;
    return `<button type="button" data-action="to-${key}"${key===section?' class="active" aria-current="page"':""}>
      ${icon(key)}<span>${title}</span>${Number.isInteger(count)?`<span class="count">${count}</span>`:""}
    </button>`;
  }).join("");
  const endpoint=String(state.endpoint||location.host).replace(/^https:\/\//,"");
  const title=draft?draft.id?translate("Edit policy","编辑策略"):translate("New policy","新建策略"):
    ({policies:translate("Routing policies","分流策略"),upstreams:translate("Network exits","网络出口"),subscriptions:translate("Profile delivery","配置交付")}[section]||headings[section]);
  element("overline").innerHTML=icon("shield")+`<span>${escapeHTML(endpoint)}</span>`;
  element("title").textContent=title;
  element("actions").innerHTML=headerButtons();
  element("privacy").textContent=translate("Server controls cover only connections delivered to this service.","本页仅管理已交给这台服务器的连接。");
  const version=section==="members"?directory?.version:state.version;
  element("revision").textContent=!version?"":section==="members"?
    translate(`Access revision ${version}`,`权限版本 ${version}`):
    translate(`Rev. ${version} · ${dateTime(state.now)}`,`版本 ${version} · ${dateTime(state.now)}`);
  element("view").innerHTML=draft?editor():({overview,policies,credentials:clients,upstreams,subscriptions,members,assigned})[section]();
  if(draft){observeGraph();updateDraftActions();}
}
async function navigate(key,filter=""){
  if(!Object.hasOwn(pages(),key))key=isOwner()?"overview":"assigned";
  if(key==="members"){
    try{await loadDirectory();}
    catch(error){
      if(state&&section==="members"){directory=null;markStale();render();}
      throw error;
    }
  }
  else directory=null;
  draft=null;
  section=key;
  resetFilters();
  filterPolicy=filter;
  render();
  element("content").focus({preventScroll:true});
  window.scrollTo(0,0);
}
async function refresh(){
  await sync();
  await navigate(section);
  toast(translate("Refreshed","已刷新"));
}
async function logout(){
  await request("logout",{});
  showLogin();
}
function dispatch(action,id){
  if(action==="dismiss")return closeModal();
  if(action==="language"){
    language=language==="en"?"zh":"en";
    if(state)render();
    else{translateShell();element("login-error").textContent="";}
    return;
  }
  if(!state)return;
  if(action==="refresh")return discard(refresh);
  if(action==="logout")return discard(logout);
  if(!isOwner()){
    if(action==="toggle-assigned")return toggleAssigned(id);
    return;
  }
  if(enrollment&&canManage()){
    if(action==="show-enrollment")return revealEnrollment(id);
    if(action==="copy-enrollment")return copyEnrollment(id);
  }
  if(canManage()&&section==="members"&&directory){
    if(action==="new-member")return editMember();
    if(action==="revoke-member")return revokeMember(byID(directory.members,id));
    if(action==="edit-member"){
      const m=byID(directory.members,id);
      return m&&editMember(m);
    }
  }
  if(action.startsWith("to-"))return discard(()=>navigate(action.slice(3)));
  const index=Number(id);
  const credential=byID(state.credentials,id);
  const upstream=byID(state.upstreams,id);
  const policy=byID(state.policies,id);
  switch(action){
    case "check":return checkExit(id);
    case "edit-upstream":return editUpstream(upstream);
    case "new-upstream":return editUpstream();
    case "toggle-upstream":return upstreamChange(upstream);
    case "delete-upstream":return upstreamChange(upstream,true);
    case "new-policy":return editorStart();
    case "edit-policy":return editorStart(policy);
    case "clone-policy":return editorStart(policy,true);
    case "delete-policy":
      return confirmAction(translate("Delete policy","删除策略"),translate(`Permanently remove “${policy.name}”?`,`永久删除「${policy.name}」？`),
        translate("Delete","删除"),()=>mutate("delete-policy",{id},()=>{},saved()));
    case "undo":
      return confirmAction(translate("Restore previous rules?","恢复上一版规则？"),translate("Replace the current policy and discard any draft. Linked credentials will use the restored rules.","当前策略将被替换，草稿将被丢弃。所有关联凭据将改用恢复的规则。"),
        translate("Restore","恢复"),()=>mutate("undo-policy",{id},()=>{},saved()));
    case "add-rule":return ruleDialog(-1);
    case "edit-rule":return ruleDialog(index);
    case "select-condition":draft.focus=index;return redrawBoard(false);
    case "connect-exit":return connect(draft.focus,id);
    case "move-up":return reorder(index,index-1);
    case "move-down":return reorder(index,index+1);
    case "remove-rule":
      draft.plan.rules.splice(index,1);
      draft.focus=index<draft.plan.rules.length?index:-1;
      return redrawBoard();
    case "graph":
    case "text":return switchEditor(action);
    case "import":return importRules();
    case "export-rules":return download(draft.mode==="text"?draft.source:planText(draft.plan)+"\n","pathloom-rules.txt");
    case "validate":return currentPlan().then(plan=>toast(translate("Valid draft","规则有效")+" · "+rulesCount(plan.rules.length)));
    case "save-policy":return savePolicy();
    case "filter-policy":return navigate("credentials",id);
    case "clear-filter":resetFilters();return render();
    case "new-credential":return editCredential();
    case "edit-credential":return editCredential(credential);
    case "toggle-credential":
    case "rotate":
    case "revoke":return credentialChange(credential,action);
    case "new-subscription":return delivery(credential,true);
    case "unsubscribe":return unsubscribe(byID(state.subscriptions,id));
    case "export":
    case "proxy":return delivery(credential,false,action==="proxy");
    case "reveal":return revealSecret();
    case "copy-secret":return copySecret();
    case "save-secret":
      if(!secret||secretUntil<=Date.now())return closeModal();
      download(secret.content,secret.filename,true);
      element("secret-status").textContent=translate("Check your private downloads. If the file is missing, use Copy instead.","请在私有下载目录核对文件。如果没有收到文件，请使用复制。");
  }
}
function cleanOTP(input){
  const value=input.value.normalize("NFKC").replace(/[ \t\u00a0\u202f-]/g,"");
  if(/^[0-9]{0,6}$/.test(value))input.value=value;
}
element("login-otp").addEventListener("input",event=>cleanOTP(event.currentTarget));
element("login").addEventListener("submit",event=>{
  event.preventDefault();
  run(element("login-submit"),async()=>{
    element("login-error").textContent="";
    const key=element("login-key").value.trim();
    cleanOTP(element("login-otp"));
    const otp=element("login-otp").value.trim();
    element("login").reset();
    await request("login",{key,otp});
    await sync();
    await navigate(isOwner()?"overview":"assigned");
  });
});
element("retry").addEventListener("click",()=>run(element("retry"),start));
element("dialog-form").addEventListener("submit",event=>{
  event.preventDefault();
  if(!modalHandler)return;
  element("dialog-error").textContent="";
  run(element("confirm"),modalHandler);
});
element("dialog-form").addEventListener("input",updateMemberForm);
element("dialog-form").addEventListener("change",updateMemberForm);
element("modal").addEventListener("cancel",event=>{
  event.preventDefault();
  if(!pending)closeModal();
});
element("view").addEventListener("submit",event=>{
  event.preventDefault();
  if(event.target.id==="test-route")run(event.submitter,previewRoute);
});
element("view").addEventListener("input",event=>{
  const source=event.target;
  if(source.id==="policy-name")draft.name=source.value;
  if(source.id==="script")draft.source=source.value;
  if(source.id==="test-host")draft.preview=source.value;
  if(source.id==="script"||source.id==="test-host")element("preview-result").hidden=true;
  if(source.id==="query"){
    search=source.value;
    element("credentials").innerHTML=clientRows();
  }
  updateDraftActions();
});
element("view").addEventListener("change",event=>{
  const source=event.target;
  if(source.id==="filter-policy")filterPolicy=source.value;
  if(source.id==="filter-kind")filterType=source.value;
  if(source.id==="filter-kind"||source.id==="filter-policy")element("credentials").innerHTML=clientRows();
});
document.addEventListener("click",event=>{
  const button=event.target.closest("button[data-action]");
  if(!button||button.disabled)return;
  event.preventDefault();
  run(button,()=>dispatch(button.dataset.action,button.dataset.id||""));
});
element("view").addEventListener("dragstart",event=>{
  const block=event.target.closest("[data-source]");
  if(!block||pending||!draft||!event.dataTransfer){event.preventDefault();return;}
  dragIndex=Number(block.dataset.source);
  event.dataTransfer.setData("text/plain","Pathloom");
  event.dataTransfer.effectAllowed="move";
});
function dropZone(target){
  const block=target.closest('[data-source],[data-action="connect-exit"]');
  if(!block||dragIndex===null||pending||!draft)return;
  if(block.hasAttribute("data-source")&&(dragIndex===-1||Number(block.dataset.source)===-1))return;
  return block;
}
element("view").addEventListener("dragover",event=>{
  const block=dropZone(event.target);
  if(!block)return;
  event.preventDefault();
  if(event.dataTransfer)event.dataTransfer.dropEffect="move";
  block.classList.add("drop");
});
element("view").addEventListener("dragleave",event=>{
  const block=dropZone(event.target);
  if(block&&!block.contains(event.relatedTarget))block.classList.remove("drop");
});
element("view").addEventListener("drop",event=>{
  const block=dropZone(event.target);
  if(!block)return;
  event.preventDefault();
  const from=dragIndex;
  clearDrag();
  if(block.hasAttribute("data-source"))reorder(from,Number(block.dataset.source));
  else connect(from,block.dataset.id);
});
document.addEventListener("dragend",clearDrag);
document.addEventListener("dragover",event=>event.preventDefault());
document.addEventListener("drop",event=>{event.preventDefault();clearDrag();});
window.addEventListener("scroll",()=>{if(draft)drawWires();},{passive:true});
window.addEventListener("resize",()=>{if(draft)drawWires();});
window.addEventListener("beforeunload",event=>{
  if(dirty()){event.preventDefault();event.returnValue="";}
});
window.addEventListener("pagehide",clearUI);
window.addEventListener("pageshow",event=>{
  if(!event.persisted)return;
  element("splash").hidden=false;
  run(null,start);
});
function reviewDelegation(){
  if(!state||isOwner()||pending||document.hidden)return;
  run(null,async()=>checkSession(await request("session")));
}
// A read-only session check never extends a delegated login.
setInterval(reviewDelegation,60000);
document.addEventListener("visibilitychange",()=>{
  if(document.hidden)conceal();
  else reviewDelegation();
  if((secret||enrollment)&&Date.now()>=secretUntil)closeModal();
});
translateShell();
run(null,start);
