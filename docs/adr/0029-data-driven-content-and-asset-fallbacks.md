# Data-driven content with visible asset fallbacks

Ships, biomes, asteroid families, resources, achievements, and public presentation references are authored as external, stable-ID content definitions and validated before use. Public definitions are shared by server and Go client, while hidden loot probabilities remain server-only; a missing visual asset resolves to an obvious placeholder in development rather than crashing or rendering invisibly, with validation reporting the missing reference before release.

