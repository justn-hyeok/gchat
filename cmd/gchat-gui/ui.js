"use strict";
const $ = (s) => document.querySelector(s);
const form = $("form"),
  input = $("textarea"),
  dialog = $("dialog"),
  timeline = $("#messages");
const buffers = new Map();
let demo,
  spaces = [],
  drafts = [],
  active,
  messages = [],
  review,
  seq = 0,
  listSeq = 0,
  sending = false;
const example = [
  [
    "design",
    "제품 디자인",
    "김서윤",
    "새 검색 화면에서 필터를 접어두면 어떨까요?",
    "좋아요. 검색어를 입력하면 최근 필터부터 보여줄게요.",
    "모바일에서도 한 손으로 열 수 있게 아래에 두면 좋겠어요.",
  ],
  [
    "min",
    "박민준",
    "박민준",
    "내일 리뷰 가능할까요?",
    "네, 오전 10시 좋아요.",
    "캘린더에 추가해 둘게요.",
  ],
  [
    "studio",
    "스튜디오",
    "이하늘",
    "촬영본 정리했어요.",
    "고마워요!",
    "첫 번째 사진부터 확인 부탁드려요.",
  ],
  [
    "books",
    "독서 모임",
    "정우진",
    "이번에는 어떤 책을 읽을까요?",
    "지난번 추천해 주신 에세이는 어때요?",
    "좋습니다. 금요일에 만나요!",
  ],
];
const sampleRooms = example.map(([alias, name], i) => ({
  alias,
  name,
  space: "spaces/" + alias,
  type: i === 1 ? "DM" : "SPACE",
}));
const sampleMessages = example.map(([, , sender, ...lines]) =>
  lines.map((text, i) => ({
    text,
    sender,
    mine: i === 1,
    at: new Date(Date.now() - (30 - i * 12) * 60000).toISOString(),
  })),
);
const draftName = (d) => spaces.find((r) => r.space === d.space)?.name || d.target || d.space;
let sampleDrafts = [];
async function api(path, data = {}) {
  if (demo) {
    const index = sampleRooms.findIndex((r) => r.space === data.space);
    switch (path) {
      case "rooms":
        return sampleRooms;
      case "read":
        return sampleMessages[index];
      case "drafts":
        return sampleDrafts;
      case "draft": {
        const d = { ...data, target: data.alias, id: crypto.randomUUID() };
        sampleDrafts.unshift(d);
        return d;
      }
      case "send":
        sampleMessages[index].push({
          mine: true,
          text: data.text,
          at: new Date().toISOString(),
        });
        sampleDrafts = sampleDrafts.filter((d) => d.id !== data.id);
        return { status: "sent" };
    }
  }
  const res = await fetch("/" + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  });
  if (!res.ok) throw Error("request");
  return res.json();
}
function add(parent, tag, text, cls) {
  const el = document.createElement(tag);
  if (text != null) el.textContent = text;
  if (cls) el.className = cls;
  parent.append(el);
  return el;
}
function status(s) {
  $("#status").textContent = s;
}
function list() {
  const box = $("#rooms"),
    saved = $("#saved").getAttribute("aria-pressed") === "true";
  box.replaceChildren();
  const query = $("#search").value.trim().toLowerCase();
  for (const item of saved ? drafts : spaces) {
    const name = saved ? draftName(item) : item.name || item.space;
    const info = saved ? item.text : item.alias || item.type;
    if (!(name + " " + info + " " + (item.target || "")).toLowerCase().includes(query)) continue;
    const row = add(box, "button", null, "room");
    row.setAttribute(
      "aria-current",
      String(!saved && item.space === active?.space),
    );
    add(row, "span", Array.from(name)[0], "avatar");
    const lines = add(row, "div");
    add(lines, "span", name, "ellipsis");
    add(lines, "small", info || "첨부파일");
    if (item.active)
      add(
        row,
        "time",
        new Date(item.active).toLocaleDateString("ko", {
          month: "numeric",
          day: "numeric",
        }),
      );
    row.onclick = () => (saved ? preview(item) : openRoom(item));
  }
  if (!box.childElementCount)
    add(
      box,
      "p",
      query
        ? "검색 결과가 없습니다."
        : saved
          ? "저장된 초안이 없습니다."
          : "대화방이 없습니다.",
    );
}
function tab(saved) {
  $("#saved").setAttribute("aria-pressed", String(saved));
  $("#all").setAttribute("aria-pressed", String(!saved));
  $("#search").value = "";
  list();
}
function draw(more) {
  timeline.replaceChildren();
  if (more)
    add(timeline, "button", "이전 메시지 보기").onclick = () => load(true);
  let date;
  for (const m of messages) {
    const at = new Date(m.at),
      today = at.toLocaleDateString("ko", {
        month: "long",
        day: "numeric",
        weekday: "short",
      });
    if (today !== date) add(timeline, "div", (date = today), "day");
    const group = add(timeline, "article", null, m.mine ? "mine" : "");
    add(
      group,
      "small",
      (m.mine ? "나" : m.sender) +
        " · " +
        at.toLocaleTimeString("ko", { hour: "2-digit", minute: "2-digit" }),
    );
    if (m.text) add(group, "div", m.text, "bubble");
    for (const a of m.attachments || [])
      add(group, "div", "첨부 · " + a.name, "bubble");
    if (m.hits?.length)
      add(group, "small", "민감 정보 " + m.hits.length + "건 가림");
    if (m.reactions) add(group, "small", m.reactions);
  }
  if (!messages.length) add(timeline, "p", "아직 메시지가 없습니다.");
  timeline.scrollTop = timeline.scrollHeight;
}
async function load(older = false) {
  const ticket = ++seq,
    room = active,
    before = older ? messages[0]?.at : "";
  const height = timeline.scrollHeight,
    top = timeline.scrollTop;
  status("불러오는 중…");
  try {
    const batch = await api("read", { space: room.space, before });
    if (ticket !== seq) return;
    messages = older ? [...batch, ...messages] : batch;
    draw(batch.length === 40);
    if (older) timeline.scrollTop = timeline.scrollHeight - height + top;
    status(room.alias ? "" : "읽기 전용 · gchat target add로 방을 등록하세요.");
    form.hidden = !room.alias;
  } catch {
    if (ticket === seq)
      status("대화를 불러오지 못했습니다. 새로고침해 주세요.");
  }
}
function openRoom(room) {
  active = room;
  document.body.classList.add("chat");
  $("#title").textContent = room.name || room.space;
  $("#subtitle").textContent = [room.type, room.alias, room.space]
    .filter(Boolean)
    .join(" · ");
  input.value = buffers.get(room.space) || "";
  form.hidden = true;
  timeline.replaceChildren();
  list();
  return load();
}
async function refresh() {
  const ticket = ++listSeq;
  $("#refresh").disabled = true;
  try {
    const data = await api("rooms");
    if (ticket !== listSeq) return;
    spaces = data;
    list();
    const room = spaces.find((r) => r.space === active?.space);
    if (room && document.body.classList.contains("chat")) await openRoom(room);
    else if (room) active = room;
    else if (
      !active &&
      spaces.length &&
      matchMedia("(min-width:681px)").matches
    )
      await openRoom(spaces[0]);
    else if (active) {
      ++seq;
      active = null;
      timeline.replaceChildren();
      form.hidden = true;
      $("#title").textContent = "대화를 선택하세요";
      $("#subtitle").textContent = "";
      document.body.classList.remove("chat");
    }
  } catch {
    $("#rooms").replaceChildren();
    add(
      $("#rooms"),
      "p",
      "목록을 불러오지 못했습니다. 터미널에서 gchat auth 후 새로고침하세요.",
    );
  } finally {
    $("#refresh").disabled = false;
  }
}
function preview(d) {
  review = d;
  $("#to").textContent = draftName(d);
  $("#destination").textContent = d.target + " · " + d.space;
  $("pre").textContent =
    d.text + (d.attachments ? "\n첨부 " + d.attachments + "개" : "");
  $("#notice").textContent = demo
    ? "데모 대화에만 표시됩니다."
    : "전송하려면 기기 확인창에서 받는 방과 원문을 확인하세요.";
  $("#send").textContent = demo ? "데모에서 보내기" : "전송 확인";
  $("#send").disabled = false;
  dialog.showModal();
}
form.onsubmit = async (e) => {
  e.preventDefault();
  const room = active,
    text = input.value,
    btn = form.querySelector("button");
  if (!room?.alias || !text.trim() || btn.disabled) return;
  btn.disabled = true;
  try {
    const d = await api("draft", {
      space: room.space,
      alias: room.alias,
      text,
    });
    if (buffers.get(room.space) === text) {
      buffers.delete(room.space);
      if (active === room) input.value = "";
    }
    if (active === room && !dialog.open) preview(d);
  } catch {
    status("초안 저장 실패 · 방 등록과 메시지 내용을 확인하세요.");
  } finally {
    btn.disabled = false;
  }
};
$("#send").onclick = async () => {
  if (sending) return;
  sending = true;
  $("#send").disabled = $("#cancel").disabled = true;
  $("#notice").textContent = "확인 대기 중…";
  const d = review;
  let result;
  try {
    result = await api("send", {
      space: d.space,
      id: d.id,
      hash: d.hash,
      ...(demo ? { text: d.text } : {}),
    });
  } catch {}
  sending = false;
  $("#cancel").disabled = false;
  if (result?.status === "sent") {
    dialog.close();
    tab(false);
    const room = spaces.find((r) => r.space === d.space);
    if (room) await openRoom(room);
  } else {
    $("#notice").textContent =
      result?.status === "not_sent"
        ? "전송되지 않았습니다. 초안 목록에서 다시 확인하세요."
        : "전송 여부가 불분명합니다. 다시 보내지 말고 대화방을 확인하세요.";
  }
};
dialog.oncancel = (e) => {
  if (sending) e.preventDefault();
};
$("#cancel").onclick = () => dialog.close();
dialog.onclose = () => {
  if ($("#saved").getAttribute("aria-pressed") === "true") $("#saved").click();
};
input.oninput = () => buffers.set(active.space, input.value);
input.onkeydown = (e) => {
  if (!e.isComposing && e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
    e.preventDefault();
    form.requestSubmit();
  }
};
$("#search").oninput = list;
$("#back").onclick = () => document.body.classList.remove("chat");
$("#all").onclick = () => tab(false);
$("#saved").onclick = async () => {
  try {
    drafts = await api("drafts");
    tab(true);
  } catch {
    $("#rooms").replaceChildren();
    add($("#rooms"), "p", "초안을 불러오지 못했습니다.");
  }
};
$("#refresh").onclick = () => {
  if ($("#saved").getAttribute("aria-pressed") === "true") $("#saved").click();
  else refresh();
};
api("mode")
  .then(async (mode) => {
    demo = mode.demo;
    $("#mode").textContent = demo ? "데모" : "로컬";
    await refresh();
  })
  .catch(() => add($("#rooms"), "p", "gchat-gui 서버 연결을 확인하세요."));

// Refresh only a visible conversation at the live edge. Leave history and
// the review dialog alone and discard responses after navigation.
let polling = false;
setInterval(async () => {
  const atEnd = () => timeline.scrollHeight - timeline.clientHeight - timeline.scrollTop < 12;
  if (demo !== false || !active || polling || dialog.open || document.hidden ||
      !timeline.clientHeight || !atEnd() || messages.length > 40) return;
  const ticket = seq;
  polling = true;
  try {
    const batch = await api("read", { space: active.space });
    if (ticket === seq && !dialog.open && atEnd() && JSON.stringify(messages) !== JSON.stringify(batch)) {
      messages = batch;
      draw(batch.length === 40);
    }
  } catch {
    if (ticket === seq) status("자동 갱신 실패 · 새로고침해 주세요.");
  } finally {
    polling = false;
  }
}, 30000);
