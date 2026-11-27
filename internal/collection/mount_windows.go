package collection

// Windows reports disconnected mapped drives and UNC shares as access errors.
func (*Store) initMount(string) error { return nil }
