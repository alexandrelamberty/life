package model

// Entity names the kind of object in the change log, outbox and bases tables.
type Entity string

const (
	EntityCollection Entity = "collection"
	EntityItem       Entity = "item"
	EntityDav        Entity = "dav"
	EntityAttachment Entity = "attachment"
	// EntityEntry is a feed's entry (decision 0116): written by the server;
	// devices push only its read and starred state.
	EntityEntry Entity = "entry"
)

// Op is a mutation in the change log or outbox.
type Op string

const (
	OpPut    Op = "put"
	OpDelete Op = "delete"
)
