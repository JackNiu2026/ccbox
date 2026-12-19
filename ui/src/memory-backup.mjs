export const memoryAvailable = (status, remote) =>
  Boolean(status?.local_vm_storage && !remote && status.guest_system !== "windows-remote");

export function conversationText(raw, user, assistant) {
  const messages = [];
  for (const line of raw.split("\n")) {
    let row;
    try { row = JSON.parse(line); } catch { continue; }
    if (row?.isSidechain || !["user", "assistant"].includes(row?.type)) continue;
    const content = row.message?.content;
    const text = typeof content === "string" ? content : Array.isArray(content)
      ? content.filter(block => block?.type === "text" && typeof block.text === "string").map(block => block.text).join("\n")
      : "";
    if (text.trim()) messages.push((row.type === "user" ? user : assistant) + "\n" + text);
  }
  return messages.join("\n\n");
}
