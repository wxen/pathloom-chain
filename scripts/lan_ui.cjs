"use strict";

// Fully synthetic LAN bridge. No listener, deployed site, credentials or network.
const assert=require("node:assert/strict");
const fs=require("node:fs");
const path=require("node:path");
const {chromium}=require("playwright");
const base=path.resolve(__dirname,"../internal/chain/ui");
const origin="https://server.invalid";
const headers={
  "Cache-Control":"no-store",
  "Content-Security-Policy":"default-src 'none'; font-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'",
  "Referrer-Policy":"no-referrer"
};
function model(){
  const sites=[
    {id:"studio",name:"Design studio",online:true,canWrite:true},
    {id:"workshop",name:"Workshop · 工作室",online:true,canWrite:true},
    {id:"archive",name:"Archive",online:true,canWrite:false},
    {id:"offline",name:"Offline lab",online:false,canWrite:false}
  ];
  const row=(n,exit,active=true)=>({port:String(n),active,exit,exits:["direct","webshare","proxy-seller","custom-exit"],services:[],domains:[]});
  const catalog=Array.from({length:14},(_,i)=>({id:"website-"+i,name:"Sample service "+(i+1),domains:["portal"+i+".example.org"]}));
  catalog[0].name="Service <one> & partners";
  const extensions=[
    {id:"calls",name:"Conferencing · 视频会议",domains:["call.example.org","media.example.org"]},
    {id:"team",name:"Collaboration",domains:["media.example.org","chat.example.org"]},
    {id:"studio",name:"Studio tools",domains:["files.example.org"]}
  ];
  const state=Object.fromEntries(sites.map((s,i)=>[s.id,{
    site:s.id,version:i+1,appliedVersion:i+1,canPublish:s.canWrite,previous:false,trunkConnected:true,
    ports:[row(1,"proxy-seller"),row(4,"webshare"),row(6,"direct",false)],
    catalog,extensions
  }]));
  state.studio.ports[0].services=["website-0"];
  state.studio.ports[0].domains=["call.example.org","kept.example.org"];
  const previous={},requests=[],failures=[];
  const control={role:"owner",session:200,access:true,error:0,dropped:false};
  const route=async intercepted=>{
    const req=intercepted.request(),url=new URL(req.url()),name=url.pathname;
    const reply=(json,status=200)=>intercepted.fulfill({headers,json,status});
    try{
      assert.equal(url.origin,origin);
      assert.equal(url.search,"");
      const file={"/lan":"lan.html","/lan.js":"lan.js","/lan.css":"lan.css","/mark.svg":"mark.svg","/console-han.woff2":"console-han.woff2"}[name];
      if(file){
        assert.equal(req.method(),"GET");
        return intercepted.fulfill({headers,body:fs.readFileSync(path.join(base,file)),contentType:{
          html:"text/html; charset=utf-8",css:"text/css",js:"text/javascript",svg:"image/svg+xml",woff2:"font/woff2"
        }[file.split(".")[1]]});
      }
      const action=name.replace("/api/lan/","");
      requests.push({action,method:req.method()});
      if(req.method()==="GET"){
        if(name==="/api/session")return reply({role:control.role,lanAvailable:control.access,csrf:"synthetic"},control.session);
        assert.equal(name,"/api/lan/sites");
        return reply({sites});
      }
      assert.equal(req.method(),"POST");
      assert.equal(req.headers().origin,origin);
      assert.equal(req.headers()["x-csrf-token"],"synthetic");
      assert.equal(req.headers()["content-type"],"application/json");
      assert.equal(req.headers().referer,origin+"/lan");
      const b=req.postDataJSON();
      requests.at(-1).body=b;
      const s=sites.find(x=>x.id===b.site),saved=state[b.site];
      assert(s?.online&&saved);
      if(action==="state"){
        assert.deepEqual(b,{site:s.id});
        return reply(saved);
      }
      assert(s.canWrite);
      if(control.error)return reply({error:"synthetic-private-detail"},control.error);
      if(b.version!==saved.version)return reply({},409);
      if(action==="save"){
        assert.deepEqual(Object.keys(b).sort(),["device","port","site","version"]);
        assert.deepEqual(Object.keys(b.device).sort(),["domains","exit","services"]);
        const item=saved.ports.find(x=>x.port===b.port);
        assert(item.exits.includes(b.device.exit));
        assert(b.device.services.every(id=>catalog.some(s=>s.id===id)));
        assert.equal(b.device.domains.length,new Set(b.device.domains).size);
        assert(b.device.domains.length<=128);
        previous[s.id]=structuredClone(saved.ports);
        Object.assign(item,b.device);
        saved.previous=true;saved.version++;
      }else{
        assert.deepEqual(b,{site:s.id,version:saved.version,confirm:true});
        if(action==="publish"){
          assert(saved.canPublish);
          saved.appliedVersion=saved.version;
        }else{
          assert.equal(action,"undo");
          assert(saved.previous);
          [previous[s.id],saved.ports]=[saved.ports,previous[s.id]];
          saved.version++;
        }
      }
      return control.dropped?reply({},502):reply(saved);
    }catch(e){failures.push(e.message);return intercepted.abort()}
  };
  return {control,state,requests,sites,route,failures};
}

async function test(){
  const fixture=model(),{state,control,requests,failures,sites}=fixture;
  const browser=await chromium.launch({channel:"chrome",headless:true,args:["--disable-background-networking","--disable-sync","--no-first-run","--disable-component-update","--host-resolver-rules=MAP * ~NOTFOUND"]});
  let layouts=0;
  try{
    const context=await browser.newContext({viewport:{width:1300,height:1060},hasTouch:true,serviceWorkers:"block",offline:true,acceptDownloads:false});
    await context.route("**/*",fixture.route);
    await context.routeWebSocket("**/*",ws=>{failures.push("websocket");return ws.close()});
    const page=await context.newPage();
    page.setDefaultTimeout(5000);
    page.on("pageerror",e=>failures.push(e.message));
    const l=s=>page.locator(s);
    const click=s=>l(s).click();
    const txt=s=>l(s).innerText();
    const val=s=>l(s).inputValue();
    const port=id=>click('[data-port="'+id+'"]');
    const tab=name=>click('[data-tab="'+name+'"]');
    const toggle=id=>click('.toggle[data-id="'+id+'"]');
    const idle=()=>l('#workspace[aria-busy="false"]').waitFor({state:"attached"});
    const selectSite=async id=>{await l("#site").selectOption(id);await idle()};
    const refresh=async()=>{await click("#refresh");await idle()};
    const save=async()=>{await click("#save");await idle()};
    const writes=()=>requests.filter(r=>["save","undo","publish"].includes(r.action));
    const choose=async id=>{await l("#exit").selectOption(id)};
    const widthCheck=async()=>{
      const problems=await page.evaluate(()=>{
        const issues=[];
        if(document.documentElement.scrollWidth>innerWidth+1)issues.push("body");
        for(const x of document.querySelectorAll(".card,.row,button,.group,dialog[open],.host,.name,.meta,.buttons,#ports,#rules")){
          const r=x.getBoundingClientRect();
          if(!r.width || !r.height)continue;
          if(r.left< -1 || r.right>innerWidth+1 || x.scrollWidth>x.clientWidth+1)issues.push(x.id||x.className);
        }
        return [innerWidth,...issues];
      });
      assert.equal(problems.length,1,problems.join(","));
      layouts++;
    };
    const shot=async name=>{
      if(process.argv[2]==="--preview="+name){
        const data=await page.screenshot({fullPage:!(await l("#confirm").isVisible()),animations:"disabled"});
        process.stdout.write(data.toString("base64"));
        return true;
      }
      return false;
    };
    await page.goto(origin+"/lan");
    await idle();
    await l("#site").waitFor();
    assert.equal(await val("#site"),"studio");
    assert.equal(await val("#exit"),"proxy-seller");
    assert.equal(await l("#ports button").count(),3);
    assert.equal(await l(".item").count(),8);
    assert.equal(await l("one").count(),0);
    assert(await l("#publish").isDisabled());
    assert(await l("#save").isDisabled());
    assert.equal(await txt("#host-count"),"3 unique hosts");
    await click("#next");
    assert.equal(await l(".item").count(),6);
    await l("#search").fill("portal0");
    assert.equal(await l(".item").count(),1);
    await toggle("website-0");
    await tab("extensions");
    assert.equal(await l('.toggle[data-id="calls"]').getAttribute("aria-checked"),"mixed");
    await toggle("calls");
    await toggle("team");
    assert.equal(await txt("#host-count"),"4 unique hosts");
    await click('[data-id="team"] summary');
    await l('[data-id="team"] input[data-host="chat.example.org"]').uncheck();
    assert.equal(await txt("#host-count"),"3 unique hosts");
    await choose("direct");
    await click("#changes summary");
    assert.match(await txt("#changes"),/Hub egress/);
    if(await shot("desktop"))return;
    for(const width of [320,360,390,430,589,590,768,884,885,950,1080,1240]){
      await page.setViewportSize({width,height:910});
      await widthCheck();
      await click("#language");
      await widthCheck();
      if(width===390 && await shot("phone"))return;
      await click("#language");
    }
    await tab("custom");
    assert.equal(await txt(".host-row .host"),"kept.example.org");
    for(const bad of ["*.example.org","localhost","1.2.3.4","http://site.example.org","portal0.example.org","kept.example.org"]){
      await l("#host").fill(bad);
      await click("#add");assert(await l("#error").isVisible());
    }
    await l("#host").fill("EXTRA.Example.ORG.");
    await port("4");
    await choose("custom-exit");
    assert(await l("#publish").isDisabled());
    await selectSite("workshop");
    assert.equal(await val("#exit"),"proxy-seller");
    await choose("webshare");
    await selectSite("studio");
    assert.equal(await val("#exit"),"custom-exit");
    await port("1");
    assert.equal(await val("#host"),"EXTRA.Example.ORG.");
    assert(await l("#save").isDisabled());
    await click("#add");
    assert.equal(writes().length,0);
    await save();
    assert.deepEqual(writes()[0].body,{
      site:"studio",version:1,port:"1",device:{exit:"direct",services:[],domains:["call.example.org","extra.example.org","kept.example.org","media.example.org"]}
    });
    assert.equal(state.studio.ports[1].exit,"webshare");
    assert.equal(state.studio.appliedVersion,1);
    assert(await l("#publish").isDisabled());
    await port("4");
    assert.equal(await val("#exit"),"custom-exit");
    await save();
    assert(await l("#publish").isEnabled());
    await click("#publish");
    assert.equal(await l("#confirm .summary").count(),3);
    assert.match(await txt("#confirm"),/Hub egress/);
    assert.equal(writes().length,2);
    await click("#cancel");
    assert.equal(writes().length,2);
    await page.setViewportSize({width:320,height:640});
    await click("#language");
    await click("#publish");await widthCheck();
    assert.match(await txt("#confirm"),/所有端口/);
    if(await shot("publish"))return;
    await click("#confirm-action");await idle();
    assert.equal(state.studio.appliedVersion,3);
    assert.equal(writes().length,3);
    await click("#undo");
    assert.match(await txt("#confirm"),/恢复/);
    await click("#confirm-action");await idle();
    assert.equal(state.studio.version,4);
    assert.equal(state.studio.appliedVersion,3);
    assert.equal(state.studio.ports[1].exit,"webshare");
    await click("#language");

    // Simultaneous saved changes require explicit comparison. Refresh alone
    // cannot discard the local selection or transmit another save.
    await choose("direct");
    state.studio.ports[1].exit="proxy-seller";
    state.studio.version++;
    await save();
    assert.match(await txt("#message"),/revision changed/);
    assert(await l("#save").isDisabled());
    const count=writes().length;
    await refresh();
    assert.equal(await val("#exit"),"direct");
    assert(await l("#conflict").isVisible());
    await choose("webshare");
    assert(await l("#publish").isDisabled());
    await choose("direct");
    assert(await l("#save").isDisabled());
    assert.equal(writes().length,count);
    await click("#keep");await click("#confirm-action");
    assert(await l("#save").isEnabled());
    assert.equal(writes().length,count);
    control.error=503;
    await save();
    assert.match(await txt("#message"),/not confirmed/);
    assert.doesNotMatch(await txt("body"),/synthetic-private/);
    assert.equal(writes().length,count+1);
    assert.equal(await val("#exit"),"direct");
    await refresh();
    assert(await l("#save").isEnabled());
    control.error=0;control.dropped=true;
    await save();
    assert.equal(writes().length,count+2);
    assert.equal(state.studio.ports[1].exit,"direct");
    assert(await l("#save").isDisabled());
    control.dropped=false;
    await refresh();
    assert.equal(writes().length,count+2);
    assert(await l("#save").isDisabled());
    await choose("webshare");
    control.error=401;
    await save();
    assert.equal(await l("#ports").count(),0);
    assert.match(await txt("#message"),/Sign in/);
    assert.equal(await l("#message a").getAttribute("target"),"_blank");
    control.error=0;
    await refresh();
    assert.equal(await val("#exit"),"webshare");
    assert(await l("#save").isEnabled());
    control.role="operator";
    await refresh();
    assert.equal(await l("#ports").count(),0);
    assert.match(await txt("#message"),/owner/);
    control.role="owner";
    await refresh();
    assert.equal(await val("#exit"),"webshare");
    sites[0].online=false;
    await refresh();
    assert(await l("#exit").isDisabled());
    assert.equal(await val("#exit"),"webshare");
    sites[0].online=true;
    await refresh();
    await click("#discard");await click("#confirm-action");
    assert.equal(await val("#exit"),"direct");
    await selectSite("archive");
    assert(await l("#exit").isDisabled());
    assert(await l("#save").isDisabled());
    await selectSite("offline");
    assert.equal(await l("#exit").count(),0);
    await selectSite("workshop");
    assert.equal(await val("#exit"),"webshare");
    await click("#discard");await click("#confirm-action");
    state.workshop.ports[0].domains=Array.from({length:128},(_,i)=>"host"+i+".example.org");
    await refresh();
    await tab("extensions");
    await toggle("calls");
    assert.match(await txt("#error"),/128/);
    assert(await l("#save").isDisabled());
    await choose("webshare");
    const firstPort=state.workshop.ports.shift();
    state.workshop.version++;
    await refresh();
    assert(await l(".detached").isVisible());
    assert(await l("#publish").isDisabled());
    state.workshop.ports.push(firstPort);
    await refresh();
    await port("1");
    assert.equal(await val("#exit"),"webshare");
    state.workshop.ports.pop();
    await refresh();
    await click(".detached summary");
    await click('[data-act="discard-missing"]');
    await click("#confirm-action");
    assert.equal(await l(".detached").count(),0);
    assert(await l("#publish").isEnabled());
    assert.equal(await page.evaluate(()=>localStorage.length+sessionStorage.length),0);
    assert.deepEqual(failures,[]);
    console.log(JSON.stringify({layouts,writes:writes().length,requests:requests.length,external:0,failures:0}));
  }finally{await browser.close()}
}
test().catch(e=>{console.error(e);process.exitCode=1});
