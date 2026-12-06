// Package views holds the console front end: index.html, css/ and js/, and the Mini App page in mini/.
package views

import "embed"

// FS is the front end files rooted at the views directory.
//
//go:embed index.html css js mini
var FS embed.FS
