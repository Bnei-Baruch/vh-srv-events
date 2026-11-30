package api

import (
	"net/http"
	"time"
)

// newServer replaces gin's Run, which builds an http.Server with every timeout
// at zero: a client can open a connection, dribble its headers or body, and
// hold a goroutine and a file descriptor for as long as it likes, without ever
// completing a request.
//
// ReadHeaderTimeout is what stops that; it is short because headers are small.
//
// ReadTimeout covers the whole request, body included. Thirty seconds: requests
// here are small JSON bodies.
//
// WriteTimeout covers handler execution plus writing the response. It is left
// unset on purpose. POST /v1/notification/event sends its emails inside the
// request (FetchUsersAndSendEmail, on the request's context). A write deadline
// would close the connection part-way, which also cancels that context: some
// recipients get the email, the admin sees a failure and retries, and those get
// it twice. Bound it once the sending moves out of the request.
//
// IdleTimeout closes keep-alive connections nobody is using.
func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}
