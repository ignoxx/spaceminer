# Single-host MVP deployment

The MVP deploys as one game-server process on one persistent Linux host, whether that host is a VPS or a managed platform such as Railway. SQLite remains on durable local storage; the volume-backup mechanism is selected with the host before release. Horizontal actor clustering, multiple world servers, and distributed deployment are deferred until measured requirements justify them.

Graceful shutdown uses Hollywood's staged `Poison()` lifecycle rather than stopping every actor concurrently: ingress stops first, the world actor drains and stops, the persistence actor then drains its save queue with a 10-second shutdown deadline, and remaining actors stop last. Actors release their own resources from `actor.Stopped`; forced termination may remain lossy under the accepted MVP persistence model.
