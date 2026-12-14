# Repository Authoring Rules

These rules apply to all educational content in this repository, including new chapters, revisions, interview questions, exercises, and trace-the-execution prompts.

## Questions must have revealable suggested answers

**Every learner-facing question or exercise MUST have its own `Show suggested answer` section immediately after the prompt.** This includes interview questions, coding exercises, design questions, comprehension checks, and inline "Your task" prompts.

Use GitHub-native collapsible Markdown:

```md
**Question:** Why does this work?

<details>
<summary>Show suggested answer</summary>

Explain the expected reasoning and any important limitations.

</details>
```

- **One question, one answer toggle.** Do not put several questions under a single shared solution disclosure.
- Use the exact summary text **`Show suggested answer`** for consistency.
- Answers must be substantively useful: explain the reasoning, invariants, trade-offs, and failure cases when relevant, rather than only stating the result.
- Keep the answers hidden by default so readers can try independently.
- Put the answer directly after its question, before the next question.
- When a prompt asks the reader to write code, provide a concise solution approach or a working reference solution, and indicate assumptions.
- Do not introduce unanswered rhetorical questions in learning material: either make them declarative or give them a corresponding revealable answer.
- Questions inside code blocks, quotations, links, ordinary FAQ headings used as section names, or titles are not learner exercises; they do not require disclosures unless they explicitly ask the reader to respond.
- When editing old material, bring any questions you touch into compliance. Before submitting a chapter, scan the whole changed document to check every learner-facing question.

## Progressive code examples

- All multi-step tutorials **must provide independently runnable source and tests for each meaningful stage** instead of introducing the final implementation immediately.
- Begin with the smallest correct implementation under stated assumptions; explain a concrete limitation before introducing the next capability.
- Each chapter section should link **first** to its own stage and tests, and describe the change from the previous stage.
- Mark deliberately limited examples clearly (e.g., a single-goroutine FIFO is not concurrency-safe).
- Place consolidated reference implementations only after the stage sequence and preserve old reference paths when migrating.
- Follow [BOOK_PLAN.md](BOOK_PLAN.md) for full teaching progression requirements.

## Mermaid diagrams must parse before publication

- Use fenced `mermaid` blocks for diagrams; avoid unescaped semicolons in Mermaid sequence-note text because Mermaid treats `;` as a statement separator.
- Validate every new or edited diagram using `npm install` and `npm run check:mermaid`; GitHub CI runs the same check on pushes and pull requests.
- Use simple, compatible Mermaid syntax and verify the rendered preview after the syntax check; parser success is necessary but not a guarantee of good visual layout.

## Go example formatting

- Every Go example and test should use standard `gofmt` formatting before submission.
- Prefer readable multi-line implementations over compressed one-line functions in teaching code, even when `gofmt` would accept the one-line form.
- Run `gofmt -w examples/workqueue` after editing the workqueue examples; GitHub CI enforces `gofmt -l examples/workqueue`.

## Other guidelines

Follow [CONTRIBUTING.md](CONTRIBUTING.md). Prefer correct, runnable Go examples, clear invariants, and public Kubernetes references. Educational examples must be distinguished from production `client-go` behavior.
