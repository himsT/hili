import { readFileSync } from "node:fs";

const css = readFileSync(new URL("../src/styles/tokens.css", import.meta.url), "utf8");
const tokens = {};
for (const match of css.matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})\s*;/g)) {
  tokens[match[1]] = match[2];
}

function luminance(hex) {
  const channels = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
  const linear = channels.map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2];
}

function ratio(a, b) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

const failures = [];
function require(fg, bg, min = 4.5) {
  const a = tokens[fg];
  const b = tokens[bg];
  if (!a || !b) {
    failures.push(`missing token ${!a ? fg : bg}`);
    return;
  }
  const value = ratio(a, b);
  if (value < min) {
    failures.push(`${fg} ${a} on ${bg} ${b}: ${value.toFixed(2)} < ${min}`);
  }
}

for (const bg of ["--bg", "--bg-soft", "--bg-inset"]) {
  for (const fg of ["--ink", "--ink-2", "--ink-3", "--ink-4"]) require(fg, bg);
}
require("--accent", "--bg");
require("--accent", "--accent-soft");
require("--danger", "--bg");
require("--local", "--bg");
require("--source", "--bg");

if (failures.length > 0) {
  console.error("Contrast check failed:");
  for (const item of failures) console.error(`  ${item}`);
  process.exit(1);
}
console.log("contrast check passed");
