"use strict";

const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const fs = require("node:fs");
const https = require("node:https");
const path = require("node:path");
const {chromium}=require("playwright");
const port=Number(process.argv[2]);
const origin=`https://127.0.0.1:${port}`;
const stats={posts:0,policies:0,devices:0,api:0,exports:0,singleUse:false,recurring:false,logout:false,external:0,errors:0,members:0};

function retrieve(url,ca){
  if(!url.startsWith(origin+"/subscriptions/"))throw new Error("Unexpected delivery origin");
  const address=new URL(url);
  assert.equal(address.origin,origin);
  return new Promise((resolve,reject)=>{
    const request=https.get(address,{ca,agent:false,minVersion:"TLSv1.3",timeout:4000},response=>{
      let text="";
      response.setEncoding("utf8");
      response.on("data",block=>{text+=block;});
      response.on("end",()=>resolve({status:response.statusCode,content:text}));
      response.on("error",reject);
    });
    request.on("error",reject);
    request.on("timeout",()=>request.destroy(new Error("Request timeout")));
  });
}


// This fixture only uses fresh enrollments issued by the disposable loopback hub.
function fixtureCode(seed){
  const alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  const bits=Array.from(seed,ch=>{
    const n=alphabet.indexOf(ch);
    assert.ok(n>=0);
    return n.toString(2).padStart(5,"0");
  }).join("");
  const octets=Buffer.from(bits.match(/.{8}/g).map(s=>parseInt(s,2)));
  const step=Buffer.alloc(8);
  step.writeBigUInt64BE(BigInt(Math.floor(Date.now()/30000)));
  const digest=crypto.createHmac("sha1",octets).update(step).digest();
  octets.fill(0);
  return String((digest.readUInt32BE(digest.at(-1)&15)&0x7fffffff)%1000000).padStart(6,"0");
}
async function assignedMember(browser,role,key,seed){
  const page=await browser.newPage({viewport:{width:320,height:640},hasTouch:true,isMobile:true,serviceWorkers:"block",acceptDownloads:false});
  page.setDefaultTimeout(5000);
  page.on("pageerror",()=>{stats.errors++;});
  await page.route("**/*",route=>{
    const req=route.request();
    const url=new URL(req.url());
    const allowed= req.method()==="GET"?["/nodes","/nodes.css","/console-han.woff2","/nodes.js","/mark.svg","/api/info","/api/session","/api/nodes/summary"]:
      req.method()==="POST"?["/api/login","/api/logout",...(role==="operator"?["/api/nodes/toggle-credential"]:[])]:[];
    if(url.origin!==origin||url.search||url.hash||url.username||url.password||!allowed.includes(url.pathname)){
      stats.external++;
      return route.abort();
    }
    if(req.method()==="POST")stats.posts++;
    return route.continue();
  });
  const find=s=>page.locator(s);
  const idle=()=>find("body:not([aria-busy])").waitFor({state:"attached"});
  const tap=async s=>{await find(s).first().tap();await idle();};
  await page.goto(origin+"/nodes");
  await find("#signin").waitFor();
  await find("#login-key").fill(key);
  await find("#login-otp").fill(fixtureCode(seed));
  await tap("#login-submit");
  await find("#workspace").waitFor();
  assert.equal(await find("#workspace").getAttribute("data-role"),role);
  assert.equal(await find("#classic[href],#lan[href],#navigation button,[data-action=export]").count(),0);
  assert.equal(await find(".assigned-row").count(),1);
  const toggle="[data-action=toggle-assigned]";
  assert.equal(await find(toggle).count(),role==="operator"?1:0);
  if(role==="operator"){
    for(const label of ["Pause","Resume"]){
      assert.equal(await find(toggle).innerText(),label);
      await tap(toggle);
      await tap("#confirm");
    }
  }
  return async()=>{
    await tap("[data-action=refresh]");
    assert.ok(await find("#signin").isVisible());
    assert.equal(await find("#view").textContent(),"");
    assert.equal(await page.evaluate(()=>localStorage.length+sessionStorage.length),0);
    await page.close();
  };
}

let phase="setup";
async function exercise(page,ca){
  const find=selector=>page.locator(selector);
  const byID=id=>find("#"+id);
  const ready=()=>find("body:not([aria-busy])").waitFor({state:"attached"});
  const click=async target=>{await target.click();await ready();};
  const use=(action,id)=>click(find(`[data-action="${action}"]${id?`[data-id="${id}"]`:""}`).first());
  const fill=(id,value)=>byID(id).fill(value);
  const select=(id,value)=>byID(id).selectOption(value);
  const submit=()=>click(byID("confirm"));
  const close=()=>click(byID("dismiss"));
  const text=id=>byID(id).innerText();
  const capture=async()=>{
    await use("reveal");
    const value=await byID("secret").inputValue();
    assert.ok(value.length>15);
    await close();
    assert.ok(!(await page.content()).includes(value));
    return value;
  };
  const snapshot=()=>page.evaluate(async()=>{
    const response=await fetch("/api/nodes",{credentials:"same-origin",cache:"no-store"});
    if(!response.ok)return {code:response.status};
    const result=await response.json();
    if(/"password":|"username":|"digest":|"url":/.test(JSON.stringify(result)))throw new Error("Unexpected state field");
    return {credentials:result.credentials,policies:result.policies,upstreams:result.upstreams,subscriptions:result.subscriptions};
  });
  phase="login";
  await page.goto(origin+"/");
  await byID("login-key").waitFor();
  const payload=JSON.parse(fs.readFileSync(0,"utf8"));
  await fill("login-key",payload.key);
  await fill("login-otp",payload.otp);
  await click(byID("login-submit"));
  await byID("workspace").waitFor();
  assert.equal(await text("title"),"Overview");
  assert.equal((await snapshot()).credentials.length,0);
  assert.equal(await byID("classic").getAttribute("href"),"/classic");
  phase="inherited exit";
  await use("to-upstreams");
  assert.match(await text("view"),/Inherited/);
  await use("toggle-upstream","sample");
  await submit();
  assert.equal((await snapshot()).upstreams[0].enabled,true);
  phase="new exit";
  await use("new-upstream");
  await fill("upstream-id","fixture");
  await fill("upstream-label","自建出口");
  await select("provider","generic");
  await fill("endpoint","https://relay.example.net:9443");
  await fill("upstream-user","sample");
  await fill("upstream-password",crypto.randomBytes(16).toString("hex"));
  await byID("upstream-enabled").check();
  await submit();
  assert.equal((await snapshot()).upstreams.filter(item=>item.authenticated).length,1);
  // Local fixture only. Saving a disabled preset never sends a probe.
  phase="fixed ISP preset";
  await use("new-upstream");
  await fill("upstream-id","fixed-isp");
  await fill("upstream-label","Assigned fixture");
  await select("provider","oxylabs");
  await fill("endpoint","https://disp.oxylabs.io:8000");
  const beforeInvalid=stats.posts;
  await submit();
  assert.equal(stats.posts,beforeInvalid);
  assert.equal(await byID("fixed-isp-hint").isVisible(),true);
  await fill("endpoint","https://disp.oxylabs.io:8001");
  await submit();
  const isp=(await snapshot()).upstreams.find(row=>row.id==="fixed-isp");
  assert.equal(isp.provider,"generic");
  assert.equal(isp.transport,"tls");
  assert.equal(isp.enabled,false);
  assert.equal(isp.authenticated,false);
  await use("edit-upstream","fixed-isp");
  assert.equal(await byID("provider").inputValue(),"oxylabs");
  assert.equal(await byID("endpoint").inputValue(),"https://disp.oxylabs.io:8001");
  await close();
  await use("delete-upstream","fixed-isp");
  await submit();
  assert.equal((await snapshot()).upstreams.some(row=>row.id==="fixed-isp"),false);
  stats.fixedISP=true;
  phase="policies";
  await use("to-policies");
  for(const [name,id] of [["Primary","direct"],["Archive","sample"],["备用出口","fixture"]]){
    await use("new-policy");
    await fill("policy-name",name);
    await use("connect-exit",id);
    if(id==="direct"){
      await use("text");
      await fill("script","rules:\n  - DOMAIN-SUFFIX,example.org,sample\n  - IP-CIDR,203.0.113.0/24,REJECT\n  - MATCH,DIRECT\n");
      await use("graph");
      await fill("test-host","https://docs.example.org/privacy?ignored=1");
      await click(find("#test-route button"));
      assert.match(await text("preview-result"),/Inherited/);
      await fill("test-host","docs.example.net");
      await click(find("#test-route button"));
      assert.match(await text("preview-result"),/DNS/);
    }
    await use("save-policy");
    stats.policies++;
  }
  const policies=(await snapshot()).policies;
  assert.equal(policies.length,3);
  phase="device credentials";
  await use("to-credentials");
  for(const policy of policies){
    await use("new-credential");
    await fill("client-name","设备 "+policy.name);
    await select("client-policy",policy.id);
    await submit();
    await close();
    stats.devices++;
  }
  phase="integration credential";
  await use("new-credential");
  await fill("client-name","API fixture");
  await select("client-kind","api");
  await fill("quota","4");
  await fill("rate-up","12.5");
  await fill("rate-down","32");
  await fill("concurrency","2");
  await submit();
  const account=(await snapshot()).credentials.find(item=>item.kind==="api");
  assert.equal(account.rateUp,12800);
  assert.equal(account.quota,4194304);
  assert.equal(account.concurrency,2);
  stats.api++;
  await use("proxy",account.id);
  await submit();
  const proxyURL=new URL(await capture());
  assert.ok(proxyURL.origin===origin&&proxyURL.username===account.id&&proxyURL.password.length>20);
  phase="rotation";
  await use("rotate",account.id);
  await submit();
  await use("proxy",account.id);
  await submit();
  const rotated=new URL(await capture());
  assert.ok(rotated.password!==proxyURL.password);
  phase="batch exports";
  await use("to-subscriptions");
  for(const format of ["mihomo","shadowrocket","nodes"]){
    await use("export");
    await select("format",format);
    const items=await find("#modal input[name=items]").all();
    assert.equal(items.length,3);
    for(const item of items)await item.check();
    await submit();
    const data=await capture();
    if(format==="mihomo")assert.ok(data.includes("mode: rule")&&(data.match(/type: trojan/g)||[]).length===3);
    if(format==="shadowrocket")assert.ok(data.includes("[Proxy]")&&(data.match(/ = trojan,/g)||[]).length===3);
    if(format==="nodes")assert.ok((Buffer.from(data,"base64").toString("utf8").match(/trojan:\/\//g)||[]).length===3);
    stats.exports++;
  }
  phase="one-time and recurring links";
  for(const once of [true,false]){
    await use("new-subscription");
    await fill("subscription-name",once?"One":"Live");
    if(!once)await byID("once").uncheck();
    await find("#modal input[name=items]").first().check();
    await submit();
    const address=await capture();
    const first=await retrieve(address,ca);
    const second=await retrieve(address,ca);
    assert.ok(first.status===200&&first.content.includes("mode: rule"));
    assert.equal(second.status,once?404:200);
    if(once){
      await use("refresh");
      stats.singleUse=true;
    }else{
      await use("unsubscribe");
      await submit();
      assert.equal((await retrieve(address,ca)).status,404);
      stats.recurring=true;
    }
    assert.equal((await snapshot()).subscriptions.length,0);
  }
  phase="edit shared policy";
  await use("to-policies");
  const policy=policies.find(entry=>entry.name==="Primary");
  await use("edit-policy",policy.id);
  await use("select-condition","-1");
  await use("connect-exit","sample");
  await use("save-policy");
  await submit();
  assert.equal((await snapshot()).policies.find(item=>item.id===policy.id).plan.default,"sample");
  await use("edit-policy",policy.id);
  await use("undo",policy.id);
  await submit();
  assert.equal((await snapshot()).policies.find(item=>item.id===policy.id).plan.default,"direct");
  phase="pause and revoke";
  await use("to-credentials");
  await use("toggle-credential",account.id);
  await submit();
  assert.equal((await snapshot()).credentials.find(item=>item.id===account.id).enabled,false);
  await use("revoke",account.id);
  await submit();
  assert.equal((await snapshot()).credentials.length,3);
  phase="member enrollment and revocation";
  await page.setViewportSize({width:375,height:740});
  await use("to-members");
  await use("new-member");
  await fill("member-name","Temporary viewer");
  await find("#assignment-list input").first().check();
  await submit();
  await use("show-enrollment","key");
  const viewerKey=await text("enroll-key");
  assert.ok(viewerKey.length>20);
  await use("show-enrollment","otp");
  const viewerSeed=await text("enroll-otp");
  assert.equal(await byID("enroll-key").textContent(),"");
  assert.ok(await byID("enroll-qr").isVisible());
  assert.equal(await byID("enroll-qr").evaluate(el=>el.width),400);
  await close();
  assert.equal(await find("#enroll-key,#enroll-otp,#enroll-qr").count(),0);
  phase="viewer mobile sign-in";
  const viewerRemoved=await assignedMember(page.context().browser(),"viewer",viewerKey,viewerSeed);
  phase="viewer scope update";
  await use("edit-member");
  await select("member-role","operator");
  await find("#assignment-list input").last().check();
  await submit();
  assert.match(await text("view"),/2 credentials/);
  await viewerRemoved();
  await use("revoke-member");
  await submit();
  assert.equal(await find(".member-row").count(),0);
  assert.equal((await snapshot()).credentials.length,3);
  stats.members++;
  phase="operator enrollment";
  await use("new-member");
  await fill("member-name","Temporary operator");
  await select("member-role","operator");
  await find("#assignment-list input").first().check();
  await submit();
  await use("show-enrollment","key");
  const operatorKey=await text("enroll-key");
  await use("show-enrollment","otp");
  const operatorSeed=await text("enroll-otp");
  await close();
  phase="operator mobile pause and resume";
  const operatorRemoved=await assignedMember(page.context().browser(),"operator",operatorKey,operatorSeed);
  phase="operator revocation";
  await use("revoke-member");
  await submit();
  await operatorRemoved();
  stats.members++;
  await use("to-credentials");
  phase="sign out";
  await click(find("#workspace [data-action=language]"));
  assert.equal(await text("title"),"访问凭据");
  await click(byID("logout"));
  assert.equal((await snapshot()).code,401);
  stats.logout=true;
  assert.equal(stats.external,0);
  assert.equal(stats.errors,0);
}

async function main(){
  if(!Number.isSafeInteger(port)||port<1024||port>65535||!path.basename(process.cwd()).startsWith("pathloom-nodes-"))throw new Error("Run the Python launcher");
  const ca=fs.readFileSync("owner/local.pem");
  const certificate=new crypto.X509Certificate(ca);
  const spki=crypto.createHash("sha256").update(certificate.publicKey.export({format:"der",type:"spki"})).digest("base64");
  const args=["--disable-background-networking","--disable-component-update","--disable-sync","--disable-domain-reliability","--disable-default-apps","--no-first-run","--no-proxy-server","--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1","--ignore-certificate-errors-spki-list="+spki];
  const browser=await chromium.launch({channel:"chrome",headless:true,args});
  try{
    const page=await browser.newPage({serviceWorkers:"block",acceptDownloads:false});
    page.setDefaultTimeout(5000);
    page.on("pageerror",()=>{stats.errors++;});
    page.on("console",message=>{if(message.type()==="error"&&!message.text().includes("Failed to load resource"))stats.errors++;});
    const allowed=/^\/api\/(?:login|logout|access\/(?:create|update|revoke)|nodes\/(?:parse|preview|upstream|toggle-upstream|delete-upstream|credential|toggle-credential|policy|undo-policy|export|subscription|unsubscribe|revoke|rotate))$/;
    await page.route("**/*",route=>{
      const request=route.request();
      const url=new URL(request.url());
      const writable=request.method()==="POST"&&allowed.test(url.pathname);
      const readable=request.method()==="GET"&&["/","/nodes.css","/console-han.woff2","/nodes.js","/mark.svg","/api/info","/api/nodes","/api/access","/api/session"].includes(url.pathname);
      if(url.origin!==origin||url.search||url.hash||url.username||url.password||(!writable&&!readable)){
        stats.external++;
        return route.abort();
      }
      if(writable)stats.posts++;
      return route.continue();
    });
    await exercise(page,ca);
  } finally {
    await browser.close();
  }
  console.log(JSON.stringify(stats));
}

main().catch(error=>{
  const line=error.stack?.match(/nodes_ui_live\.cjs:([0-9]+)/)?.[1]||"unknown";
  console.error("Local test failed in "+phase+" at line "+line);
  process.exitCode=1;
});
