package storage

// Memory is an in-process Store with the same rules as Postgres, for tests
// and quick local runs. Each domain keeps its own state and lock in
// memory_<domain>.go.
type Memory struct {
	*memAccounts
	*memPersist
	*memCDKeys
	*memPeerchat
	*memSake
	*memNews
	*memClubs
	*memNAS
	*memEA
}

var _ Store = (*Memory)(nil)

// NewMemory returns an empty store.
func NewMemory() *Memory {
	acct := newMemAccounts()
	m := &Memory{
		memAccounts: acct, memPersist: newMemPersist(), memCDKeys: newMemCDKeys(),
		memPeerchat: newMemPeerchat(), memSake: newMemSake(),
		memNews: newMemNews(), memClubs: newMemClubs(), memNAS: newMemNAS(), memEA: newMemEA(acct),
	}
	return m
}
