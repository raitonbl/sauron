# Anti-patterns

Check each before you finish.

- **A step written from memory or reworded.** Copy it from the live vocabulary; a sentence of another configuration may not exist in this one.
- **A sentence invented for a check the vocabulary lacks.** Tell the user it is missing instead.
- **A scenario that holds the Git host, the engine, a timeout or a credential.** The configuration holds them: https://raitonbl.github.io/sauron/concepts/configuration/.
- **A secret in a feature file, the index, the values file or a preset file.**
- **Scenarios that rely on each other without a group.** How scenarios are ordered: https://raitonbl.github.io/sauron/concepts/units-of-test/#units-of-test.
- **A fixed value repeated across scenarios** that changes per environment. Make it a parameter: [values and parameters](values-and-parameters.md).
- **An edit in a Git project's clone.** Edit the user's checkout and push: https://raitonbl.github.io/sauron/concepts/ai-agents/#writing-feature-files.
- **A run started without the user's yes,** or a project removed, a run cancelled or a project fetched without asking.
- **Stopping at INVALID.** Fix every problem and validate again until it reports none.
- **A fact stated from memory.** A flag, a key, a message or a limit comes from its page on https://raitonbl.github.io/sauron/, read now.
