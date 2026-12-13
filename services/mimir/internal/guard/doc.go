// Package guard refuses requests that could come from another web site through the owner's
// browser: a foreign Host (DNS rebinding) or a request the browser marks as cross-site
// (spec 007 FR-009).
package guard
