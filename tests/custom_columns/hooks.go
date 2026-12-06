package custom_columns

import "fmt"

// String implements fmt.Stringer matching Django's Author.__str__.
func (m *Author) String() string {
	return fmt.Sprintf("%s %s", m.FirstName, m.LastName)
}

// String implements fmt.Stringer matching Django's Article.__str__.
func (m *Article) String() string {
	return m.Headline
}
