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

Tutorials must introduce runnable implementations **stage by stage**, not present the finished code before the reader encounters the design problems it solves.

- Each significant section links primarily to its own stage's self-contained source file and tests.
- Begin with the simplest correct implementation under clearly stated assumptions; demonstrate a limitation before adding the next feature.
- Describe the delta from the prior stage, including the new invariant and a focused test.
- Keep every stage correct and testable for its claimed scope; do not label an intentionally single-goroutine FIFO as thread-safe.
- Show a consolidated final solution only at the end of the learning sequence or through a clearly labeled optional reference.
- Preserve existing URLs when migrating examples, and update links together with the stage structure.

See [BOOK_PLAN.md](BOOK_PLAN.md) for the recommended workqueue stages and migration notes.

## Other guidelines

Follow [CONTRIBUTING.md](CONTRIBUTING.md). Prefer correct, runnable Go examples, clear invariants, and public Kubernetes references. Educational examples must be distinguished from production `client-go` behavior.
