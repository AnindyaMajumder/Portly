package stopper

// platformGates permits single-owner native process stops.
func platformGates() gates { return gates{native: true, graceful: true} }
