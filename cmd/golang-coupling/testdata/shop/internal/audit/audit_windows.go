package audit

import "example.com/shop/internal/store"

// Last is only for the event log of Windows, which the analysis does not read.
var Last store.Record
