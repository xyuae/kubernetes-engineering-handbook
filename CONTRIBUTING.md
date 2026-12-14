# Contributing

Thank you for contributing to the Kubernetes Engineering Handbook.

- Open an issue to suggest a correction, topic or example.
- Keep prose clear, precise, and approachable to engineers new to Kubernetes.
- Every learner-facing question or exercise must be immediately followed by its own GitHub `<details><summary>Show suggested answer</summary>` section with a useful explanation. This applies to interview questions, coding tasks, and trace prompts; never group multiple answers behind a single toggle. See [AGENTS.md](AGENTS.md).
- Prefer small, self-contained examples with Go tests; run `go test -race ./...` when changing concurrent code.
- Explain the invariant each synchronization mechanism protects, and distinguish the teaching implementation from client-go's actual behavior.
- Use original examples and publicly documented Kubernetes concepts. Do not contribute confidential or proprietary information.

Contributions are reviewed before merging.

- When adding or changing Mermaid diagrams, run `npm install` and `npm run check:mermaid` before submitting a PR. This validates the actual Mermaid grammar, not only Markdown fences. Review the rendered GitHub preview as a final visual check.
