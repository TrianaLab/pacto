package delivery

// OpenAdoptionsForTest decodes and verifies an adoptions bundle the way a
// reader will, for the external round-trip test.
func OpenAdoptionsForTest(bundle []byte, trust *TrustConfig, open func(TrustedKey) (func([]byte) error, error)) (TargetAdoptionsStatement, TargetSnapshotVerdict, error) {
	var st TargetAdoptionsStatement
	if _, err := openStatement(bundle, TargetAdoptionsPredicate, &st); err != nil {
		return st, TargetSnapshotVerdict{}, err
	}
	if err := st.Predicate.Check(); err != nil {
		return st, TargetSnapshotVerdict{}, err
	}
	v, err := verifyClusterStatement(bundle, "the adoptions statement", st.Predicate.Cluster, trust, open)
	return st, v, err
}
