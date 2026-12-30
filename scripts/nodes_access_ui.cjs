"use strict";

const assert=require("node:assert/strict");
const path=require("node:path");
const {chromium}=require("playwright");
const origin="https://console.invalid";
const base=path.resolve(__dirname,"../internal/chain/ui");
const headers={
  "Cache-Control":"no-store",
  "Referrer-Policy":"no-referrer",
  "Content-Security-Policy":"default-src 'none'; style-src 'self'; img-src 'self' data:; script-src 'self'; connect-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; object-src 'none'"
};
const stats={checks:0,roles:0,screenChecks:0,writes:0,clientErrors:0};
const image="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=";
const setup={key:"synthetic-member-key",otp:"ABCDEFGHIJKLMNOPQRSTUVWXYZ234567",qr:image};
const now=Math.floor(Date.now()/1000);
const token="synthetic-check";
const memberID="pa-synthetic";
let phase="start";

function fixture(role,options={}){
  const people={version:7,members:[]};
  const credentials=Array.from({length:35},(_,i)=>({
    id:`pn-${i}`,kind:i%2===0?"api":"device",name:i===1?"A <test> & B":`Test ${i} · ${"Long label ".repeat(4)}`,
    enabled:i%3===0,expires:0,quota:400,used:10,active:i
  }));
  const summary={csrf:token,version:52,role,now,credentials:credentials.slice(0,2)};
  const owner={csrf:token,version:52,now,endpoint:origin,storageReady:true,direct:{},policies:[],
    credentials,events:[],subscriptions:[],upstreams:[]};
  let signedIn=options.startSignedIn!==false;
  const model={seen:[],writes:[],errors:[],people,summary,role,options,expired:false};
  model.route=async route=>{
    const request=route.request(),url=new URL(request.url());
    const resource={"/nodes":["nodes.html","text/html"],"/nodes.js":["nodes.js","text/javascript"],
      "/nodes.css":["nodes.css","text/css"],"/mark.svg":["mark.svg","image/svg+xml"],"/console-han.woff2":["console-han.woff2","font/woff2"]}[url.pathname];
    if(url.origin!==origin||url.username||url.password||url.hash||url.search){
      model.errors.push("unapproved location");return route.abort();
    }
    if(resource)return route.fulfill({path:path.join(base,resource[0]),contentType:resource[1]+"; charset=utf-8",headers});
    const operation=url.pathname.slice(5);
    model.seen.push(operation);
    const reply=(json,status=200)=>route.fulfill({json,status,headers});
    if(!url.pathname.startsWith("/api/")){
      model.errors.push("unexpected endpoint");return route.abort();
    }
    if(operation==="info")return reply({role:"hub",requireOTP:true});
    const posted=request.method()==="POST";
    if(posted&&request.headers().origin!==origin){
      model.errors.push("missing origin");return reply({},403);
    }
    if(operation==="login"){
      signedIn=posted;
      return reply({ok:true});
    }
    if(!signedIn||model.expired)return reply({error:"Sign in"},401);
    if(operation==="session"){
      if(options.status)return reply({error:"unsupported"},options.status);
      return reply({id:role==="owner"?"owner":memberID,name:role==="owner"?"Owner":"Member 中文",role,
        canManageAccess:options.management??(role==="owner"),csrf:token,lanAvailable:options.lan});
    }
    if(operation==="nodes"&&role==="owner")return reply(options.invalidOwner?summary:owner);
    if(operation==="access"&&role==="owner")return reply(people);
    if(operation==="nodes/summary"&&role!=="owner")return reply(summary);
    if(!posted||request.headers()["x-csrf-token"]!==token){
      model.errors.push("unauthorized read");return reply({},403);
    }
    if(operation==="logout"){signedIn=false;return reply({ok:true});}
    const data=request.postDataJSON();
    model.writes.push(operation);
    stats.writes++;
    if(options.conflict)return reply({},409);
    if(options.forbidden)return reply({},403);
    if(operation==="nodes/toggle-credential"&&role==="operator"){
      const item=summary.credentials.find(c=>c.id===data.id);
      if(!item||Object.keys(data).sort().join()!=="enabled,id,version"||data.version!==summary.version||data.enabled!==!item.enabled){
        model.errors.push("invalid operator change");return reply({},400);
      }
      item.enabled=data.enabled;
      summary.version++;
      return reply({ok:true,id:item.id});
    }
    if(role==="owner"&&operation.startsWith("access/")){
      const op=operation.slice(7);
      const fields={create:"items,name,role,version",update:"id,items,name,role,version",revoke:"id,version"};
      if(Object.keys(data).sort().join()!==fields[op]||data.version!==people.version){
        model.errors.push("invalid access revision or fields");return reply({},409);
      }
      if(op!=="revoke"&&(!["viewer","operator"].includes(data.role)||data.items.length<1||data.items.length>32||
          new Set(data.items).size!==data.items.length||!data.items.every(id=>credentials.some(c=>c.id===id)))){
        model.errors.push("invalid assignment");return reply({},400);
      }
      const id=data.id||memberID;
      people.version++;
      people.members=op==="revoke"?[]:[{id,created:now,name:data.name,role:data.role,items:data.items}];
      return reply({ok:true,id,version:people.version,...(op==="create"?setup:{})});
    }
    model.errors.push("unexpected action");
    return reply({},403);
  };
  return model;
}

async function open(browser,role,options={}){
  const model=fixture(role,options);
  const page=await browser.newPage({offline:true,viewport:{width:320,height:640},isMobile:true,hasTouch:true,
    deviceScaleFactor:1,serviceWorkers:"block",acceptDownloads:false});
  page.setDefaultTimeout(3900);
  await page.route("**/*",model.route);
  await page.addInitScript(()=>{
    const fetchRequest=window.fetch.bind(window);
    window.fetch=(resource,options)=>{
      if(typeof resource!=="string"||!resource.startsWith("/api/")||
         options?.mode!=="same-origin"||options?.referrerPolicy!=="same-origin"||
         options?.redirect!=="error"||options?.cache!=="no-store"||options?.credentials!=="same-origin"){
        throw new Error("Unexpected request options");
      }
      return fetchRequest(resource,options);
    };
  });
  page.on("pageerror",()=>{stats.clientErrors++;});
  page.on("console",event=>{
    if(event.type()==="error"&&!event.text().includes("Failed to load resource"))stats.clientErrors++;
  });
  page.on("download",()=>model.errors.push("unexpected download"));
  const find=selector=>page.locator(selector);
  const ready=async()=>find("body:not([aria-busy])").waitFor({state:"attached"});
  const tap=async selector=>{await find(selector).first().tap();await ready();};
  const use=(action,id)=>tap(`[data-action="${action}"]${id?`[data-id="${id}"]`:""}`);
  const screen=async width=>{
    await page.setViewportSize({width,height:width<400?640:900});
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
    const result=await page.evaluate(()=>{
      const ids=[...document.querySelectorAll("[id]")].map(n=>n.id);
      const over=[document.documentElement,...document.querySelectorAll("dialog[open],#navigation,#workspace header,.record")];
      const bad=over.some(n=>n.scrollWidth>n.clientWidth+1);
      return bad||ids.length!==new Set(ids).size||/\b(?:undefined|Invalid Date|NaN)\b/.test(document.body.innerText);
    });
    assert.equal(result,false);
    stats.screenChecks++;
  };
  const close=async()=>{
    assert.deepEqual(model.errors,[]);
    assert.equal(await page.evaluate(()=>localStorage.length+sessionStorage.length),0);
    assert.equal(page.url(),origin+"/nodes");
    await page.close();
    stats.checks++;
  };
  await page.goto(origin+"/nodes");
  await ready();
  return {model,page,find,ready,tap,use,screen,close};
}

async function ownerFlow(browser){
  phase="owner sign-in";
  const {model,page,find,tap,use,screen,close}=await open(browser,"owner",{lan:true,startSignedIn:false});
  await find("#login-key").fill("fixture-owner");
  await find("#login-otp").fill("000000");
  await tap("#login-submit");
  assert.equal(await find("#login-key").inputValue(),"");
  assert.equal(await find("#lan").getAttribute("href"),"/lan");
  assert.equal(await find("#classic").getAttribute("href"),"/classic");
  await use("to-members");
  for(const width of [320,375,390,480,621,768,890,900,1440])await screen(width);
  phase="owner form";
  await screen(320);
  await use("new-member");
  await screen(320);
  assert.ok(await find("#confirm").evaluate(button=>button.getBoundingClientRect().bottom<=innerHeight));
  assert.equal(await find("#member-role").inputValue(),"viewer");
  await find("#member-name").fill("owner");
  await tap("#confirm");
  assert.ok(await find("#dialog-error").isVisible());
  await find("#member-name").fill("New user");
  await tap("#confirm");
  assert.equal(model.writes.length,0);
  await find("#member-query").fill("<test>");
  assert.equal(await find("#assignment-list label:visible").count(),1);
  await tap("#assignment-list label:visible");
  await find("#member-query").fill("");
  await find("#assignment-list input").evaluateAll(items=>items.slice(0,32).forEach(item=>{if(!item.checked)item.click();}));
  assert.equal(await find("#assignment-list input:disabled").count(),3);
  await find("#assignment-list input").evaluateAll(items=>items.forEach((item,i)=>{if(i!==1&&item.checked)item.click();}));
  await tap("#confirm");
  assert.deepEqual(model.people.members[0].items,["pn-1"]);
  phase="one-time sign in";
  await screen(320);
  await use("show-enrollment","key");
  assert.ok((await find("#enroll-key").textContent())===setup.key);
  await use("show-enrollment","otp");
  assert.equal(await find("#enroll-key").textContent(),"");
  assert.ok((await find("#enroll-otp").textContent())===setup.otp);
  assert.ok(await find("#enroll-qr").isVisible());
  await screen(320);
  assert.equal(await page.evaluate(()=>document.querySelectorAll('[src^="data:"],[href^="data:"]').length),0);
  await page.evaluate(()=>{
    Object.defineProperty(document,"hidden",{configurable:true,value:true});
    document.dispatchEvent(new Event("visibilitychange"));
    delete document.hidden;
  });
  assert.equal(await find("#enroll-otp").textContent(),"");
  assert.equal(await find("#enroll-qr").isVisible(),false);
  await tap("#dismiss");
  assert.ok(!Object.values(setup).some(value=>page.url().includes(value)));
  const html=await page.content();
  assert.ok(!Object.values(setup).some(value=>html.includes(value)));
  phase="role update and revoke";
  await tap("#workspace [data-action=language]");
  assert.equal(await find("#title").textContent(),"成员管理");
  assert.equal(await find("#lan").innerText(),"局域网");
  await tap(".assignments summary");
  await screen(320);
  await use("edit-member");
  await find("#member-role").selectOption("operator");
  await tap("#assignment-list label");
  await tap("#confirm");
  assert.deepEqual(model.people.members[0].items,["pn-0","pn-1"]);
  assert.equal(model.people.members[0].role,"operator");
  await use("revoke-member");
  await tap("#dismiss");
  assert.equal(model.people.members.length,1);
  await use("revoke-member");
  await tap("#confirm");
  assert.equal(model.people.members.length,0);
  await tap("#logout");
  assert.equal(await find("#lan").getAttribute("href"),null);
  assert.deepEqual(model.writes,["access/create","access/update","access/revoke"]);
  stats.roles++;
  await close();
}

async function delegated(browser,role){
  phase=role;
  const {model,page,find,use,tap,screen,close}=await open(browser,role,{lan:true,management:true});
  assert.equal(await find("#title").textContent(),"Assigned credentials");
  for(const width of [320,390,768,1024,1440])await screen(width);
  await screen(320);
  assert.equal(await find(".assigned-row").count(),2);
  assert.equal(await find("#classic[href],#lan[href],#navigation button,[data-action=export],[data-action=new-member]").count(),0);
  assert.equal(await find("[data-action=toggle-assigned]").count(),role==="operator"?2:0);
  await tap("#workspace [data-action=language]");
  assert.equal(await find("#title").textContent(),"已分配凭据");
  await screen(320);
  if(role==="operator"){
    await use("toggle-assigned","pn-0");
    await tap("#dismiss");
    assert.equal(model.writes.length,0);
    await use("toggle-assigned","pn-0");
    await tap("#confirm");
    assert.equal(model.summary.credentials[0].enabled,false);
    await use("toggle-assigned","pn-0");
    await tap("#confirm");
    assert.equal(model.summary.credentials[0].enabled,true);
  }
  model.expired=true;
  if(role==="viewer"){
    await page.evaluate(()=>document.dispatchEvent(new Event("visibilitychange")));
    await find("#signin").waitFor();
  }else await use("refresh");
  assert.ok(await find("#signin").isVisible());
  assert.equal(await find("#view").textContent(),"");
  assert.ok(!model.seen.includes("nodes")&&!model.seen.includes("access"));
  assert.equal(await page.evaluate(()=>localStorage.length+sessionStorage.length),0);
  stats.roles++;
  await close();
}

async function boundaries(browser){
  for(const status of [404,405,403,503,401]){
    phase="compatibility "+status;
    const {model,find,close}=await open(browser,"owner",{status,lan:true});
    const legacy=status===404||status===405;
    assert.equal(model.seen.includes("nodes"),legacy);
    assert.equal(await find("#workspace").isVisible(),legacy);
    assert.equal(await find("#lan[href],[data-action=to-members]").count(),0);
    await close();
  }
  for(const args of [["owner",{status:405,invalidOwner:true}],["unknown",{}]]){
    phase="invalid state";
    const {find,close}=await open(browser,...args);
    assert.equal(await find("#workspace").isVisible(),false);
    await close();
  }
  phase="owner management disabled";
  const restricted=await open(browser,"owner",{management:false,lan:false});
  assert.equal(await restricted.find("#lan[href],[data-action=to-members]").count(),0);
  assert.ok(!restricted.model.seen.includes("access"));
  await restricted.close();
  phase="permission conflict";
  const {find,use,tap,model,close}=await open(browser,"owner",{conflict:true});
  assert.equal(await find("#lan[href]").count(),0);
  await use("to-members");
  await use("new-member");
  await find("#member-name").fill("Review");
  await tap("#assignment-list label");
  await tap("#confirm");
  assert.equal(await find("#stale").isVisible(),true);
  await tap("#confirm");
  assert.equal(model.writes.length,1);
  await tap("#dismiss");
  await use("refresh");
  assert.equal(await find("#stale").isVisible(),false);
  await close();
  phase="operator access removed";
  const denied=await open(browser,"operator",{forbidden:true});
  await denied.use("toggle-assigned","pn-0");
  await denied.tap("#confirm");
  assert.ok(await denied.find("#signin").isVisible());
  assert.equal(denied.model.writes.length,1);
  await denied.close();
}

async function main(){
  const browser=await chromium.launch({channel:"chrome",headless:true,args:["--disable-background-networking","--disable-sync","--no-first-run"]});
  try{
    await ownerFlow(browser);
    await delegated(browser,"viewer");
    await delegated(browser,"operator");
    await boundaries(browser);
    assert.equal(stats.clientErrors,0);
    console.log(JSON.stringify(stats));
  }finally{await browser.close();}
}
main().catch(error=>{
  const line=error.stack?.match(/nodes_access_ui\.cjs:(\d+)/)?.[1]||"unknown";
  console.error("Offline test failed in "+phase+" at line "+line);
  process.exitCode=1;
});
