package or_lookups

// String implements fmt.Stringer matching Django's Article.__str__.
func (m *Article) String() string {
	return m.Headline
}
