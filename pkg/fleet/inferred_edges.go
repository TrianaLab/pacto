package fleet

// inferredEnds reports whether an observed edge whose ends resolved as
// fromRes and toRes is an inferred relationship: both ends name a fleet
// service and at least one of them is an inferred service.
func inferredEnds(fromRes, toRes ObservedResolution) bool {
	known := func(r ObservedResolution) bool { return r == ObservedResolved || r == ObservedInferred }
	return known(fromRes) && known(toRes) && (fromRes == ObservedInferred || toRes == ObservedInferred)
}
