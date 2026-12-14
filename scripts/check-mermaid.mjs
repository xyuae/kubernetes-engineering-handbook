#!/usr/bin/env node
// Validate every Markdown Mermaid fence with Mermaid's own syntax parser.
// No browser, Chromium, or diagram rendering is required.
import { readdir, readFile } from 'node:fs/promises';
import { join, relative } from 'node:path';
import { JSDOM } from 'jsdom';

// Mermaid's flowchart parser calls DOMPurify, which needs a DOM during import.
// Initialize a small jsdom window before loading Mermaid; no browser renderer
// or Chromium is required for syntax parsing.
const dom = new JSDOM('<!doctype html><html><body></body></html>');
globalThis.window = dom.window;
globalThis.document = dom.window.document;
const { default: mermaid } = await import('mermaid');
mermaid.initialize({ startOnLoad: false });

const root = process.cwd();
const ignored = new Set(['.git', 'node_modules', '.mermaid-ci', 'vendor']);

async function* markdownFiles(dir) {
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    if (entry.isDirectory()) {
      if (!ignored.has(entry.name)) yield* markdownFiles(join(dir, entry.name));
    } else if (entry.isFile() && entry.name.endsWith('.md')) {
      yield join(dir, entry.name);
    }
  }
}

function extractDiagrams(source, file) {
  const lines = source.split(/\r?\n/);
  const diagrams = [];
  let startedAt = -1;
  let buffer = [];

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (startedAt < 0) {
      if (/^\s*`{3,}mermaid\s*$/.test(line)) {
        startedAt = i + 1;
        buffer = [];
      }
      continue;
    }
    if (/^\s*`{3,}\s*$/.test(line)) {
      diagrams.push({ file, line: startedAt, source: buffer.join('\n') });
      startedAt = -1;
      continue;
    }
    buffer.push(line);
  }

  if (startedAt >= 0) {
    throw new Error(`${file}:${startedAt}: unclosed mermaid code fence`);
  }
  return diagrams;
}

let total = 0;
let failures = 0;

for await (const absolutePath of markdownFiles(root)) {
  const file = relative(root, absolutePath);
  const markdown = await readFile(absolutePath, 'utf8');
  let diagrams;
  try {
    diagrams = extractDiagrams(markdown, file);
  } catch (error) {
    failures++;
    console.error(String(error));
    continue;
  }
  for (const diagram of diagrams) {
    total++;
    try {
      // Mermaid's parse() checks the real grammar, including sequence notes.
      // Parse errors should make this CI job fail before publication.
      const result = await mermaid.parse(diagram.source, { suppressErrors: false });
      if (!result) throw new Error('Mermaid rejected the diagram');
      console.log(`✓ ${file}:${diagram.line} (${result.diagramType})`);
    } catch (error) {
      failures++;
      const message = error instanceof Error ? error.message : String(error);
      console.error(`::error file=${file},line=${diagram.line}::Mermaid parse failed: ${message.replace(/\r?\n/g, ' ')}`);
      console.error(`FAIL ${file}:${diagram.line}\n${message}`);
    }
  }
}

if (total === 0) {
  console.error('No Mermaid diagrams found; verify the checker is running from the repository root.');
  process.exitCode = 1;
} else if (failures > 0) {
  console.error(`\n${failures} Mermaid diagram(s) failed validation out of ${total}.`);
  process.exitCode = 1;
} else {
  console.log(`\nValidated ${total} Mermaid diagrams successfully.`);
}
