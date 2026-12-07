package service

import "errors"

var (
	errNoGraphWriter = errors.New("connections: the authorization graph cannot be written")
	errNoGraphBatch  = errors.New("connections: the authorization graph cannot answer checks in a batch")
	errNoAgents      = errors.New("connections: no agents port to lend the connection through")
)
