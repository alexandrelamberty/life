package model

// Entity names the kind of object in the change log, outbox and bases tables.
type Entity string

const (
	EntityCollection Entity = "collection"
	EntityItem       Entity = "item"
	EntityDav        Entity = "dav"
	EntityAttachment Entity = "attachment"
)

// Op is a mutation in the change log or outbox.
type Op string

const (
	OpPut    Op = "put"
	OpDelete Op = "delete"
)
