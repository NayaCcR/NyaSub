package customhttp

import "github.com/nayaccr/nyasub/internal/integration/nyasubconverter"

// Client intentionally uses the same versioned HTTP contract as NyaSubConverter.
type Client = nyasubconverter.Client

func New() *Client { return nyasubconverter.New() }
