# Relevance-tiered updates

Live entities are published at different rates according to spatial relevance: near or interactive entities receive frequent updates, farther visible entities receive slower updates, and entities outside the interest radius are not streamed. These thresholds and rates are configuration values to be tuned against viewport, ship speed, interaction range, and measured load; they do not alter authoritative simulation.

