# Current-client compatibility gate

The MVP server supports its configured current compatibility version rather than maintaining a multi-version compatibility matrix. The client sends one monotonic integer in `ClientHello`; the server admits only an exact match. Balance-only public-content changes remain live data: compatible clients receive the normal content snapshot without a Steam update.

When a change requires client code, required assets, or a different protocol to play correctly, a Steam build is released and the server raises its minimum accepted client build/protocol. A client below that boundary receives an update-required response and cannot enter the world.
