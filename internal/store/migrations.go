package store

import "go.laravel.com/db"

// migrations builds Mailnook's schema. They are embedded in the binary and run
// every time a database opens.
var migrations []db.Migration
