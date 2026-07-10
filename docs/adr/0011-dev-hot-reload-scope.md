# Dev hot-reload scope

The development client/showcase reloads shader source and image assets while running, retaining the previous valid resource when a reload fails. UI layout/configuration reload and Go code hot reload are deferred; release builds may disable the watcher and package assets normally.

