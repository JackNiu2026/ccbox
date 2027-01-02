import React from "react";
import antigravity from "./platform-icons/antigravity.png";
import claude from "./platform-icons/claude.svg";
import codex from "./platform-icons/codex.webp";
import grok from "./platform-icons/grok.svg";

const icons = { antigravity, claude, codex, grok };

export function LauncherArt({ kind }) {
  return <img className="cc-launcher-art" src={icons[kind]} width="20" height="20" alt="" />;
}
