module example.com/ledger

go 1.27

require (
	example.com/ledger/api v0.3.0
	example.org/log v1.4.0
	example.org/log/sink v0.2.0 // indirect
)

require example.org/sql v2.1.0+incompatible

replace example.com/ledger/api => ./api

replace example.org/sql => ../sql
