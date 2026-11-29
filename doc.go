// Package mygoflow is a node editor for MyGo native UI (github.com/egoist/mygo/ui).
//
// It provides a pannable, zoomable canvas, nodes that can hold any widget,
// bezier edges, drag-to-connect, multi-select, undo/redo, snap-to-grid and a
// minimap.
//
// The caller owns the Graph and Viewport. The Editor mutates them in place and
// reports edits through the On* callbacks and reversible Change values;
// transient state such as selection and in-progress drags stays inside the
// Editor.
//
// See NewEditor to get started, and docs/API.md in the repository for the
// full reference.
package mygoflow
