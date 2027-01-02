"use strict";

const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const crypto = require("node:crypto");
const { chromium } = require("playwright");
const base = path.resolve(__dirname, "../internal/chain/ui");
const origin = "https://console.invalid";
const scenario = "Synthetic test fixture";
const challenge = crypto.randomUUID();
const responseHeaders = {
  "Cache-Control":"no-store",
  "Referrer-Policy":"no-referrer",
  "Content-Security-Policy":"default-src 'none'; style-src 'self'; img-src 'self' data:; script-src 'self'; connect-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; object-src 'none'"
};

function fixture(){
  const now=Math.floor(Date.now()/1000);
  const state={version:1,csrf:challenge,now,endpoint:origin,devicePort:8443,storageReady:true,
    upstreams:[
      {id:"primary",label:"Fixed route",provider:"webshare",transport:"ip",endpoint:"203.0.113.24:8080",inherited:true,configured:true,enabled:true,checked:now-7,latencyMs:88,healthy:true},
      {id:"archive",label:"Archive",provider:"proxy-seller",transport:"socks5",endpoint:"203.0.113.25:1080",inherited:true,configured:true,enabled:false}
    ],
    policies:[
      {id:"workshop",name:"Workshop",plan:{rules:[{kind:"DOMAIN",value:"docs.example.org",action:"direct"},{kind:"IP-CIDR",value:"198.51.100.0/24",action:"deny"}],default:"primary"},previous:false},
      {id:"archives",name:"Archives",plan:{rules:[],default:"archive"},previous:true},
      {id:"office",name:"Office",plan:{rules:[],default:"direct"},previous:false}
    ],
    credentials:[],
    subscriptions:[],
    direct:{checked:now-13,latencyMs:17,healthy:true},
    events:[{at:now-21,action:"credential",target:"Desktop"},{at:now-48,action:"upstream",target:"Fixed route"}]
  };
  for(const [index,policy] of state.policies.entries()){
    state.credentials.push({id:`client${index}`,name:`Notebook · ${policy.name}`,kind:"device",policy:policy.id,enabled:true,quota:400000,active:index,used:index*56000,concurrency:64,rateUp:0,rateDown:0,expires:0,lastSeen:now-60,created:now-3600});
  }
  let signedIn=false;
  const seen=new Set();
  const errors=[];
  let changes=0;
  const captured={};
  const route=async interception=>{
    const request=interception.request();
    const url=new URL(request.url());
    const reply=(json,status=200)=>interception.fulfill({status,json,headers:responseHeaders});
    if(url.origin!==origin||url.search||url.hash||url.username||url.password){
      errors.push("unexpected destination");
      return interception.abort();
    }
    const resource={
      "/":["nodes.html","text/html"],"/nodes":["nodes.html","text/html"],"/nodes.js":["nodes.js","text/javascript"],"/nodes.css":["nodes.css","text/css"],"/mark.svg":["mark.svg","image/svg+xml"],"/console-han.woff2":["console-han.woff2","font/woff2"]
    }[url.pathname];
    if(resource)return interception.fulfill({path:path.join(base,resource[0]),contentType:resource[1]+"; charset=utf-8",headers:responseHeaders});
    const op=url.pathname.replace(/^\/api\/(?:nodes\/)?/,"");
    const input=request.method()==="POST"?request.postDataJSON():{};
    seen.add(op);
    if(op==="info")return reply({role:"hub",requireOTP:true});
    if(op==="login"){
      signedIn=input.key===scenario&&input.otp==="654321";
      return reply({ok:signedIn},signedIn?200:401);
    }
    if(!signedIn)return reply({error:"Sign in"},401);
    if(op==="session")return reply({error:"Method not allowed"},405);
    if(op==="nodes"&&request.method()==="GET")return reply(state);
    if(request.headers()["x-csrf-token"]!==challenge||request.headers().origin!==origin||request.method()!=="POST"){
      errors.push("invalid request headers");
      return reply({},403);
    }
    if(op==="logout"){
      signedIn=false;
      return reply({ok:true});
    }
    if(input.version!==state.version)return reply({error:"Conflict"},409);
    if(op==="parse"){
      const plan={default:"",rules:[]};
      for(const line of input.source.split("\n")){
        if(!line.trim()||line.trim().startsWith("#"))continue;
        const [kind,value,raw]=line.trim().split(",");
        const action={"DIRECT":"direct","REJECT":"deny"}[raw||value]||raw||value;
        if(kind==="MATCH")plan.default=action;
        else if(["DOMAIN","DOMAIN-SUFFIX","IP-CIDR","IP-CIDR6"].includes(kind))plan.rules.push({kind,value,action});
        else return reply({error:"Invalid line 1"},400);
      }
      return plan.default?reply({ok:true,plan}):reply({error:"Missing MATCH"},400);
    }
    if(op==="preview"){
      captured.preview=input.host;
      const found=input.plan.rules.findIndex(record=>record.kind==="DOMAIN"&&record.value===input.host);
      const action=found===-1?input.plan.default:input.plan.rules[found].action;
      return reply({ok:true,action,index:found+1,needsAddress:found<0&&input.plan.rules.some(rule=>rule.kind.startsWith("IP-CIDR"))});
    }
    if(op==="check")return reply({ok:true,checked:now,latencyMs:71,healthy:true,result:"ok"});
    if(op==="export"){
      captured.export=input;
      return reply({ok:true,content:"fixture-delivery-"+input.format,filename:"pathloom-client.conf"});
    }
    const target=input.id||"fixture"+state.version;
    const remove=(key,id)=>{state[key]=state[key].filter(item=>item.id!==id);};
    const find=key=>state[key].find(item=>item.id===input.id);
    const result={ok:true,id:target};
    switch(op){
      case "upstream":{
        const {id,label,provider,endpoint,transport,enabled}=input;
        captured.upstream={username:!!input.username,password:!!input.password,metadata:input.metadataAccepted};
        const overridden=find("upstreams")?.inherited;
        remove("upstreams",id);
        state.upstreams.push({id,label,provider,endpoint,transport,enabled,overridden,configured:true,authenticated:!!input.username});
        break;
      }
      case "delete-upstream":remove("upstreams",target);break;
      case "toggle-upstream":find("upstreams").enabled=input.enabled;break;
      case "policy":{
        const previous=find("policies")?.plan;
        remove("policies",target);
        state.policies.push({id:target,plan:input.plan,name:input.name,previous:!!previous});
        captured.previous=previous;
        break;
      }
      case "undo-policy":find("policies").plan=captured.previous;break;
      case "delete-policy":remove("policies",target);break;
      case "credential":{
        remove("credentials",target);
        state.credentials.push({...input,id:target,created:now,lastSeen:0,active:0,used:0});
        break;
      }
      case "toggle-credential":find("credentials").enabled=input.enabled;break;
      case "rotate":break;
      case "revoke":remove("credentials",target);break;
      case "subscription":
        state.subscriptions.push({...input,id:target,created:now,expires:input.once?now+120:input.expires});
        result.url=origin+"/subscriptions/fixture-ticket";
        break;
      case "unsubscribe":remove("subscriptions",target);break;
      default:errors.push("unexpected action");return reply({},403);
    }
    changes++;
    state.version++;
    return reply(result);
  };
  return {state,seen,errors,route,captured,writes:()=>changes,expire:()=>{signedIn=false;}};
}

async function verify(page,model){
  const locator=selector=>page.locator(selector);
  const byID=id=>locator("#"+id);
  const action=(key,id)=>locator(`[data-action="${key}"]${id!==undefined?`[data-id="${id}"]`:""}`).first();
  const ready=async()=>locator("body:not([aria-busy])").waitFor({state:"attached"});
  const click=async target=>{await target.click();await ready();};
  const use=(name,id)=>click(action(name,id));
  const submit=()=>click(byID("confirm"));
  const enter=(name,value)=>byID(name).fill(value);
  const choose=(name,value)=>byID(name).selectOption(value);
  const width=async size=>page.setViewportSize({width:size,height:930});
  const reads=id=>byID(id).innerText();
  const screen=async section=>{
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
    const over=await page.evaluate(()=>Math.max(document.documentElement.scrollWidth-innerWidth,...[...document.querySelectorAll("dialog[open]")].map(entry=>entry.scrollWidth-entry.clientWidth)));
    const unique=await page.evaluate(()=>document.querySelectorAll("[id]").length===new Set(Array.from(document.querySelectorAll("[id]"),item=>item.id)).size);
    assert.ok(over<=1,section+" overflows by "+over);
    assert.equal(unique,true);
    assert.doesNotMatch(await page.locator("body").innerText(),/\b(?:undefined|NaN|Invalid Date)\b/);
  };
  const navigate=pageName=>use("to-"+pageName);
  const login=async()=>{
    await enter("login-key",scenario);
    await enter("login-otp","６５４ ３２１");
    assert.equal(await byID("login-otp").inputValue(),"654321");
    await click(byID("login-submit"));
    await byID("workspace").waitFor();
  };
  await page.goto(origin+"/nodes");
  await ready();
  assert.equal(await page.locator("html").getAttribute("lang"),"en");
  await screen("login");
  await click(locator("#signin [data-action=language]"));
  assert.equal(await reads("login-title"),"登录服务器");
  await click(locator("#signin [data-action=language]"));
  await login();
  assert.equal(await reads("title"),"Overview");
  const baseCount=model.writes();
  for(const size of [1440,1160,960,891,768,620,390,320]){
    await width(size);
    for(const name of ["overview","upstreams","policies","credentials","subscriptions"]){
      await navigate(name);
      await screen(name+" "+size);
      if(name==="policies"){
        await use("edit-policy","workshop");
        await screen("graph "+size);
        assert.equal(await locator("#wires path").count(),3);
        if(size===1440&&process.argv.includes("--docs")){
          for(const language of ["en","zh-CN"]){
            if((await page.locator("html").getAttribute("lang"))!==language){
              await click(locator("#workspace [data-action=language]"));
            }
            await screen("graph "+language);
            await page.screenshot({path:path.join(base,"../../../docs/nodes-"+language+".png"),fullPage:true,animations:"disabled"});
          }
          await click(locator("#workspace [data-action=language]"));
        }
        await use("edit-rule","0");
        await screen("condition "+size);
        await click(byID("dismiss"));
        await navigate("policies");
      }
    }
  }
  assert.equal(model.writes(),baseCount);
  await width(1310);
  await navigate("upstreams");
  await use("check","primary");
  assert.match(await reads("view"),/71 ms/);
  await use("toggle-upstream","archive");
  await submit();
  assert.equal(model.state.upstreams[1].enabled,true);
  await use("new-upstream");
  await enter("upstream-label","Upstream 3");
  await enter("upstream-id","fixture-alt");
  await choose("provider","generic");
  await enter("endpoint","https://proxy.example.org:8443");
  await enter("upstream-user","example-user");
  await enter("upstream-password","example-password");
  await submit();
  assert.deepEqual(model.captured.upstream,{username:true,password:true,metadata:false});
  assert.doesNotMatch(await page.content(),/example-password/);
  await use("edit-upstream","fixture-alt");
  await choose("provider","webshare");
  await choose("transport","ip");
  await enter("endpoint","203.0.113.10:8080");
  await byID("metadata").check();
  await submit();
  assert.deepEqual(model.captured.upstream,{username:false,password:false,metadata:true});
  await use("delete-upstream","fixture-alt");
  await submit();
  assert.equal(model.state.upstreams.length,2);
  await use("new-upstream");
  await enter("upstream-id","static-isp");
  await enter("upstream-label","Assigned ISP");
  await choose("transport","ip");
  await choose("provider","oxylabs");
  assert.equal(await byID("transport").inputValue(),"tls");
  assert.equal(await locator('#transport option[value="ip"]').isDisabled(),true);
  assert.equal(await locator('#transport option[value="socks5"]').isDisabled(),true);
  assert.equal(await byID("fixed-isp-hint").isVisible(),true);
  await width(390);
  await screen("fixed ISP");
  const preISP=model.writes();
  for(const address of ["https://disp.oxylabs.io:8000","http://isp.oxylabs.io:8001","https://disp.oxylabs.io.example.org:8001"]){
    await enter("endpoint",address);
    await submit();
    assert.equal(model.writes(),preISP);
  }
  await enter("endpoint","https://disp.oxylabs.io:8001");
  await submit();
  assert.equal(model.writes(),preISP+1);
  assert.deepEqual(model.captured.upstream,{username:false,password:false,metadata:false});
  model.state.upstreams.find(x=>x.id==="static-isp").provider="generic";
  await width(1310);
  await use("edit-upstream","static-isp");
  assert.equal(await byID("provider").inputValue(),"oxylabs");
  assert.equal(await byID("endpoint").inputValue(),"https://disp.oxylabs.io:8001");
  await submit();
  await use("delete-upstream","static-isp");
  await submit();
  assert.equal(model.state.upstreams.length,2);
  await navigate("policies");
  await use("new-policy");
  await enter("policy-name","Demo routing");
  await use("connect-exit","direct");
  await use("add-rule");
  await enter("rule-value","https://docs.example.org/examples?sample=1#topic");
  await choose("rule-exit","primary");
  await submit();
  assert.match(await reads("view"),/docs.example.org/);
  await use("add-rule");
  await choose("rule-kind","IP-CIDR");
  await enter("rule-value","203.0.113.0/24");
  await choose("rule-exit","deny");
  await submit();
  await use("move-up","1");
  assert.match(await action("select-condition","0").innerText(),/203\.0\.113\.0/);
  await use("move-down","0");
  await action("select-condition","0").dragTo(action("connect-exit","archive"));
  await ready();
  assert.match(await action("select-condition","0").innerText(),/Archive/);
  await action("select-condition","0").dragTo(action("select-condition","1"));
  await ready();
  assert.match(await action("select-condition","1").innerText(),/docs.example.org/);
  await use("move-up","1");
  await enter("test-host","https://docs.example.org/secret?private=2");
  await click(locator("#test-route button"));
  assert.equal(model.captured.preview,"docs.example.org");
  assert.match(await reads("preview-result"),/Rule 1/);
  await use("text");
  assert.match(await byID("script").inputValue(),/DOMAIN,docs.example.org,archive/);
  await use("export-rules");
  await use("import");
  await byID("rules-file").setInputFiles({name:"routes.yaml",mimeType:"text/yaml",buffer:Buffer.from("rules:\n - DOMAIN,api.example.org,primary\n - MATCH,DIRECT\n")});
  await submit();
  await use("validate");
  await use("graph");
  assert.match(await reads("view"),/api.example.org/);
  await use("save-policy");
  const created=model.state.policies.at(-1);
  assert.equal(created.name,"Demo routing");
  assert.equal(created.plan.rules[0].action,"primary");
  await use("edit-policy",created.id);
  await use("connect-exit","direct");
  await use("save-policy");
  await use("edit-policy",created.id);
  await use("undo",created.id);
  await submit();
  assert.equal(model.state.policies.at(-1).plan.rules[0].action,"primary");
  await use("delete-policy",created.id);
  await submit();
  assert.equal(model.state.policies.length,3);
  await use("edit-policy","workshop");
  await use("text");
  await enter("script","MATCH,REJECT\n");
  model.state.version++;
  await use("save-policy");
  assert.ok(await byID("stale").isVisible());
  assert.equal(await byID("script").inputValue(),"MATCH,REJECT\n");
  assert.ok(await action("save-policy").isDisabled());
  await click(byID("reload"));
  await submit();
  await navigate("credentials");
  await use("new-credential");
  await enter("client-name","SDK 演示");
  await choose("client-kind","api");
  await choose("client-policy","workshop");
  await enter("quota","20.5");
  await enter("rate-up","512");
  await enter("rate-down","300");
  await enter("concurrency","3");
  await submit();
  const credential=model.state.credentials.at(-1);
  assert.equal(credential.kind,"api");
  assert.equal(credential.quota,20.5*1048576);
  assert.equal(credential.rateUp,512*1024);
  assert.equal(credential.rateDown,300*1024);
  assert.equal(credential.concurrency,3);
  await use("proxy",credential.id);
  await submit();
  assert.ok(await byID("secret").isHidden());
  await use("reveal");
  assert.equal(await byID("secret").inputValue(),"fixture-delivery-proxy");
  const download=page.waitForEvent("download");
  await use("save-secret");
  const result=await download;
  assert.equal(result.suggestedFilename(),"pathloom-client.conf");
  await result.delete();
  await click(byID("dismiss"));
  assert.equal(await byID("secret").count(),0);
  await use("toggle-credential",credential.id);
  await submit();
  assert.equal(model.state.credentials.at(-1).enabled,false);
  await use("edit-credential",credential.id);
  await byID("client-enabled").check();
  await submit();
  assert.equal(model.state.credentials.at(-1).enabled,true);
  await use("rotate",credential.id);
  await submit();
  await click(byID("dismiss"));
  await use("revoke",credential.id);
  await submit();
  assert.equal(model.state.credentials.length,3);
  await navigate("subscriptions");
  for(const format of ["mihomo","shadowrocket","nodes"]){
    await use("export");
    await choose("format",format);
    for(const input of await locator('input[name="items"]').all())await input.check();
    await submit();
    assert.equal(model.captured.export.items.length,3);
    assert.equal(model.captured.export.format,format);
    await click(byID("dismiss"));
  }
  await width(375);
  await use("new-subscription");
  await enter("subscription-name","Sample");
  await choose("format","shadowrocket");
  await locator('input[name="items"]').first().check();
  await screen("one-time delivery on phone");
  await submit();
  assert.equal(model.state.subscriptions.at(-1).once,true);
  assert.equal(await byID("secret").inputValue(),"");
  await use("reveal");
  assert.equal(await byID("secret").inputValue(),origin+"/subscriptions/fixture-ticket");
  await click(byID("dismiss"));
  assert.doesNotMatch(await page.content(),/fixture-ticket/);
  await use("unsubscribe",model.state.subscriptions.at(-1).id);
  await submit();
  assert.equal(model.state.subscriptions.length,0);
  await use("new-subscription");
  await enter("subscription-name","Standard");
  await byID("once").uncheck();
  await locator('input[name="items"]').first().check();
  await submit();
  assert.equal(model.state.subscriptions.at(-1).once,false);
  await click(byID("dismiss"));
  await click(locator("#workspace [data-action=language]"));
  assert.equal(await reads("title"),"配置交付");
  for(const name of ["upstreams","credentials","policies","subscriptions","overview"]){
    await navigate(name);
    await screen("Chinese "+name);
  }
  await click(byID("logout"));
  assert.ok(await byID("signin").isVisible());
  assert.equal(await reads("view"),"");
  await login();
  model.expire();
  await use("refresh");
  assert.ok(await byID("signin").isVisible());
  assert.equal(await reads("view"),"");
  assert.doesNotMatch(await page.content(),/fixture-delivery|fixture-ticket/);
  const keys=await page.evaluate(()=>Object.keys(localStorage).length+Object.keys(sessionStorage).length);
  assert.equal(keys,0);
  assert.deepEqual(model.errors,[]);
  for(const route of ["info","login","nodes","check","upstream","toggle-upstream","delete-upstream","policy","undo-policy","delete-policy","credential","toggle-credential","rotate","revoke","parse","preview","export","subscription","unsubscribe","logout"])assert.ok(model.seen.has(route),route);
  return {widths:8,operations:model.seen.size,mutations:model.writes(),errors:model.errors.length,storage:keys};
}

async function run(){
  const browser=await chromium.launch({channel:"chrome",headless:true,args:["--disable-background-networking"]});
  try{
    const model=fixture();
    const page=await browser.newPage({offline:true,viewport:{width:1280,height:960},acceptDownloads:true,serviceWorkers:"block"});
    page.setDefaultTimeout(4000);
    page.on("pageerror",error=>model.errors.push(error.message));
    page.on("console",message=>{if(message.type()==="error"&&!message.text().includes("Failed to load resource"))model.errors.push(message.text());});
    await page.route("**/*",model.route);
    const result=await verify(page,model);
    console.log(JSON.stringify(result));
  }finally{await browser.close();}
}

run().catch(error=>{
  console.error(error.message);
  console.error(error.stack.split("\n").filter(line=>line.includes("nodes_ui")).join("\n"));
  process.exitCode=1;
});
