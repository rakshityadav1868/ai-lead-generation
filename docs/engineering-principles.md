# Engineering Principles

## Philosophy

The platform should be deterministic wherever possible.

AI reasons.

Backend executes.

The backend collects facts.

The LLM interprets facts.

---

## Principles

1. One responsibility per service.

2. Never use AI where deterministic code is sufficient.

3. Every AI output must be structured JSON.

4. Every long-running task must be asynchronous.

5. Discovery maximizes recall.

6. Qualification maximizes precision.

7. Evidence before reasoning.

8. Every expensive AI call should be cached.

9. Every phase owns its input and output.

10. Services communicate through persisted data.

11. Failures should be resumable.

12. Human approval before outreach.

13. Never duplicate responsibilities across services.

14. Every component should be replaceable.

15. Optimize for developer simplicity before micro-optimizations.