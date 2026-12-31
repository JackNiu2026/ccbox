import assert from "node:assert/strict";
import test from "node:test";
import { batchReply, nativePrompt, translationSessions } from "./translation.mjs";
import { desktopReply, replyChunks, isClaudeChat, readableEnglish, sendTranslation, translateText } from "./translation.mjs";

test("recognition stays on normal Claude chats", () => {
  const tab = {url:"https://claude.ai/chat/1"};
  assert.ok(isClaudeChat(tab));
  for (const url of ["https://claude.ai.login.test", "http://claude.ai", "https://claude.ai/login", "about:blank"])
    assert.equal(isClaudeChat({url}), false);
  for (const key of ["login", "incognito", "blocked"]) assert.equal(isClaudeChat({...tab,[key]:true}), false);
});

test("Claude web code sessions allow artifact links and isolate drafts by session", () => {
  const tab = {id:"first", document:"doc", url:"https://claude.ai/code/session_01AbC?artifact=test-123#preview"};
  assert.ok(isClaudeChat(tab));
  for (const key of ["incognito","login","blocked"]) assert.equal(isClaudeChat({...tab,[key]:true}),false);
  for (const path of ["code/session_", "code/session_a/other", "code/session_a%2Fmore", "code/settings", "code/oauth/authorize"])
    assert.equal(isClaudeChat({url:"https://claude.ai/"+path}),false);
  const sessions = translationSessions();
  const current = sessions.get("A",tab);
  current.draft = "draft";
  sessions.sent(current,"Prompt");
  const other = sessions.get("A",{...tab,url:"https://claude.ai/code/session_b"});
  assert.equal(other.prompt,"");
  assert.equal(other.draft,"");
  const start = sessions.get("A",{...tab,url:"https://claude.ai/code"});
  sessions.sent(start,"Code question",true);
  assert.equal(sessions.get("A",{...tab,document:"fresh",url:"https://claude.ai/chat/different"}).prompt,"");
  sessions.sent(start,"Code question",true);
  assert.equal(sessions.get("A",{...tab,document:"fresh"}).prompt,"Code question");
});

test("the visible pane excludes a contrasting artifact even without a prompt", async () => {
  const {conversationBounds,visibleEnglish} = await import("./translation.mjs");
  const pixels = new Uint8ClampedArray(200*100*4).fill(250);
  for(let y=6;y<100;y++) pixels.fill(12,(y*200+108)*4,(y+1)*200*4);
  const {left,right}=conversationBounds(pixels,200,100);
  assert.ok(left<.08 && right<=.54 && right>.48);
  const text=visibleEnglish("What should change?\nText\nLayout and sizes\nBackground and motion\nAdd a button\nhttps://example.org\nPassword is private\nconst something = 2;\nReply to Claude\nMore private lines");
  assert.equal(text,"What should change?\nText\nLayout and sizes\nBackground and motion\nAdd a button");
});

test("skip low-confidence OCR status lines but keep mixed-language prose", async () => {
  const {recognizedLines} = await import("./translation.mjs");
  const lines = [
    {confidence:95,text:"The files pass every check.\n"},
    {confidence:33,text:"BEIEEN full.png, Biaft 1 er%\n"},
    {confidence:64,text:"Four pages including 关于我们 are missing.\n"}
  ];
  assert.equal(recognizedLines({blocks:[{paragraphs:[{lines}]}]}),
    "The files pass every check.\nFour pages including 关于我们 are missing.");
  assert.equal(recognizedLines({text:"Hello",blocks:null}),"Hello");
});

test("strip generated subtitle styles only from translated English prose", async () => {
  const signal = new AbortController().signal;
  const tag = "{\\fn黑体\\fs22\\bord1\\shad0\\3aHBE\\4aH00\\fscx100}";
  const translated = await translateText("Hello, world!", "en", async () => tag+"你好，世界！", signal);
  assert.equal(translated, "你好，世界！");
  assert.equal(await translateText("Style "+tag, "en", async text=>text, signal), "Style "+tag);
  assert.equal(await translateText("你好", "zh", async ()=>tag+"Hello", signal), tag+"Hello");
});

test("skip interface fragments, code and non-English output", () => {
  assert.equal(readableEnglish("Claude\nNew chat\n你好啊\nconst foo = fn();\nHere are three ideas."), "Here are three ideas.");
});

test("only send once to a stable, writable guest target", async () => {
  const state = {available:true,context:"chat"};
  const events = [];
  const request = {
    valid:()=>true, caret:async()=>({...state}), compose:async value=>events.push(value.mode),
    run:action=>action((key,code,down)=>events.push([code,down])),
  };
  assert.ok(await sendTranslation(request, Promise.resolve("hello")));
  assert.deepEqual(events,["begin","commit",["Enter",true],["Enter",false]]);
  events.length = 0;
  await assert.rejects(sendTranslation({...request,caret:async()=>({...state,password:true})},Promise.resolve("hello")));
  await assert.rejects(sendTranslation({...request,valid:()=>false},Promise.resolve("hello")));
  assert.deepEqual(events,[]);
  const changed = {...request, compose: async value=>{
    events.push(value.mode);
    if (value.mode === "commit") state.context = "other";
  }};
  assert.equal(await sendTranslation(changed, Promise.resolve("hello")),false);
  assert.deepEqual(events,["begin","commit"]);
});

test("translation preserves inline code, links and complete or streaming fenced code", async () => {
  const input = "Check `file.js` at https://example.test/a\n```js\nlet x = 2;\n```\nDone\n~~~py\nprivate_code()";
  const calls = [];
  const result = await translateText(input, "en", async text => { calls.push(text); return "中文"; }, new AbortController().signal);
  assert.deepEqual(calls, ["Check","at","Done"]);
  assert.equal(result, input.replace("Check","中文").replace("at","中文").replace("Done","中文"));
});

test("a superseded translation is discarded and cannot submit later pieces", async () => {
  const controller = new AbortController();
  let calls = 0;
  await assert.rejects(translateText("分析 `x` 并解释", "zh", async () => {
    calls++;
    controller.abort();
    return "old";
  }, controller.signal), {name:"AbortError"});
  assert.equal(calls, 1);
});

test("local recognition requires the submitted prompt and stops at the composer", () => {
  const frame = "A private chat title\nPlease analyze this\ncode for me.\nHere is the answer.\nAPI key is secret\nReply to Claude...\nA different private message";
  assert.equal(desktopReply(frame,"Unrelated prompt"),"");
  assert.equal(desktopReply(frame,""),"");
  assert.equal(desktopReply(frame,"Please analyze this code for me。"),"Here is the answer.");
});
test("streaming chunks wait for partial sentences, and fit the service limit", () => {
  const value="First sentence. Second one. Waiting";
  assert.deepEqual(replyChunks(value,""),["First sentence.","Second one."]);
  assert.equal(replyChunks(value,value).at(-1),"Waiting");
  const long="Some words ".repeat(400);
  assert.ok(replyChunks(long,long).every(chunk=>chunk.length<=1200));
});

test("desktop scrolling requires a long overlap with the previously recognized reply", () => {
  const previous = "This is an English sentence with enough context to establish a match.";
  assert.equal(desktopReply("Unrelated private conversation","old question",previous), "");
  assert.equal(desktopReply(previous+"\nHere is another sentence.","old question",previous),previous+" Here is another sentence.");
});

test("native prompts require a safe complete English line from a writable composer", () => {
  assert.equal(nativePrompt("Please explain the difference."), "Please explain the difference.");
  for (const text of ["OK", "Reply to Claude...", "My API key is private", "two lines\nmay include some chrome", "Tell me more at https://private.test"])
    assert.equal(nativePrompt(text), "");
});

test("session memory is scoped by account, document, chat, and verified desktop field", () => {
  const sessions = translationSessions();
  const tab = {id:"one",document:"doc",url:"https://claude.ai/chat/one"};
  const get = (owner, other = {}) => sessions.get(owner, {...tab,...other});
  get("A").draft = "draft";
  assert.equal(get("A",{url:"https://claude.ai/chat/two"}).draft,"");
  assert.equal(get("A",{document:"different"}).draft,"");
  assert.equal(get("A").draft,"draft");
  assert.equal(get("A",{incognito:true}),null);
  assert.equal(get("B").draft,"");
  assert.equal(get("A").draft,"");
  sessions.get("A",null,"desktop","field").draft = "private";
  assert.equal(sessions.get("A",null,"desktop","other").draft,"");
  assert.equal(sessions.get("A",null,"desktop","field").draft,"private");
});

test("new-chat handoff only follows one immediate transition within the same document", () => {
  const sessions = translationSessions();
  const tab = {id:"one",document:"doc",url:"https://claude.ai/new"};
  const get = (path, other={}) => sessions.get("A",{...tab,url:"https://claude.ai/"+path,...other});
  const start = get("new");
  sessions.sent(start, "First question");
  assert.equal(get("chat/first").prompt,"First question");
  assert.equal(get("chat/second").prompt,"");
  sessions.sent(get("new"), "Other question");
  assert.equal(get("chat/third",{document:"other"}).prompt,"");
  assert.equal(get("chat/fourth").prompt,"");
  sessions.sent(get("new"),"Fresh question",true);
  sessions.cancelNavigation();
  assert.equal(get("chat/fifth",{document:"newer"}).prompt,"");
  sessions.sent(get("new"),"Direct question",true);
  assert.equal(get("chat/sixth",{document:"rotated"}).prompt,"Direct question");
  assert.equal(get("chat/seventh",{document:"rotated"}).prompt,"");
});

test("OCR preserves mixed prose and long answers without forwarding URLs, code or credentials", () => {
  const long = "This is another sentence. ".repeat(150);
  const text = desktopReply("My question\n中文 Here is the first part; see https://example.test for details.\nconst token=123;\nMy password is private\nContact abc@test.invalid\n"+long,"My question");
  assert.ok(text.startsWith("Here is the first part; see for details."));
  assert.ok(text.endsWith(long.trim()));
  assert.doesNotMatch(text,/token|password|example|abc/);
});

test("batch pending sentences without resending a translated prefix", () => {
  const chunks = replyChunks("First. Second. Third.","");
  assert.deepEqual(batchReply(chunks, []), ["First. Second. Third."]);
  assert.deepEqual(batchReply(chunks, ["First. Second."]), ["First. Second.", "Third."]);
  assert.ok(batchReply(Array(200).fill("Another sentence."),[]).every(c=>c.length<=1200));
});

test("remove protected reply fragments before chunking a long URL", () => {
  const text = "See https://example.test/" + "s".repeat(1600) + " for details.\nAPI key: abc123\nEmail me at someone@example.test\nDone.";
  assert.deepEqual(replyChunks(text,text),["See for details.","Done."]);
});
