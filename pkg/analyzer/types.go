package analyzer

import (
	"fmt"
	"strings"
)

// TypeKind represents the kind of type
type TypeKind int

const (
	TypeUnknown TypeKind = iota
	TypeInteger
	TypeLong
	TypeSingle
	TypeDouble
	TypeString
	TypeBoolean
	TypeJSON
	TypeBytes // Byte array (Go []byte) - also BSTRING
	TypePointer
	TypeChannel
	TypeArray
	TypeSlice
	TypeVoid
	TypeAny   // For Go interface{} interop
	TypeError // For Go error type
	TypeFunction
	TypeSub
	TypeStruct   // User-defined struct type
	TypeExternal // External Go type (e.g., tea.Cmd)
	TypeMap      // map[K]V
)

// StructField represents a field in a struct type
type StructField struct {
	Name string
	Type *Type
}

// Type represents a DBasic type
type Type struct {
	Kind         TypeKind
	Name         string         // Original type name
	ElementType  *Type          // For pointers, channels, arrays
	ArraySize    int            // For fixed-size arrays (-1 for dynamic)
	ParamTypes   []*Type        // For function/sub types
	ReturnTypes  []*Type        // For function types
	Fields       []*StructField // For struct types
	Implements   string         // Go interface this type implements (e.g., "tea.Model")
	PackagePath  string         // For external types: the full import path
	PackageAlias string         // For external types: the alias used in code (e.g., "tea")
	Variadic     bool           // True if function accepts variable arguments
	KeyType      *Type          // For map types

	// GoName is the exact Go type for the numeric types that share a Kind
	// with INTEGER but are not Go's int: "byte", "uint16", "int32" ...
	// Empty for the plain types, whose Go name follows from Kind.
	GoName string
	// Embedded lists the types a struct embeds (EMBED lines), by name.
	Embedded []string
	// Generic is set on a program's own type that takes type parameters
	// (TYPE Stack(OF T)). Its name alone does not name a type in Go.
	Generic bool
	// AliasOf is set on the type registered for `TYPE A = B`: the type B
	// that A is another name for.
	AliasOf *Type
	// IsError is set on a program's own type that has an `Error() AS STRING`
	// method: a value of it (or a pointer to one) can be used as an ERROR.
	IsError bool
	// FixedLen is the n of `STRING * n` (0 for an ordinary string).
	FixedLen int
	// Lower is the first subscript of an array declared with one --
	// DIM a(1 TO 10) -- and HasLower says that it was. An array declared
	// without one starts at the program's OPTION BASE.
	Lower    int
	HasLower bool
	// InRecord marks an array that is a field of a TYPE written the BASIC
	// way -- scores(1 TO 5) AS INTEGER -- and so is stored in the record.
	InRecord bool
}

// NeedsInit reports whether a variable of this type has to be set up when
// it is declared: a fixed-length string starts out as that many spaces, and
// so does every one inside a record.
func (t *Type) NeedsInit() bool {
	return t.needsInit(0)
}

func (t *Type) needsInit(depth int) bool {
	if t == nil || depth > 16 {
		return false
	}
	switch t.Kind {
	case TypeString:
		return t.FixedLen > 0
	case TypeStruct:
		for _, f := range t.Fields {
			if f.Type == nil {
				continue
			}
			// An array inside a record is part of the record; a list or a
			// pointer is something else the record merely refers to.
			ft := f.Type
			for (ft.Kind == TypeSlice || ft.Kind == TypeArray) && ft.InRecord && ft.ElementType != nil {
				ft = ft.ElementType
			}
			if (ft.Kind == TypeString || ft.Kind == TypeStruct) && ft.needsInit(depth+1) {
				return true
			}
		}
	}
	return false
}

// implementsError reports whether a value of this type satisfies Go's error
// interface by having an Error method of its own.
func (t *Type) implementsError() bool {
	if t == nil {
		return false
	}
	if t.Kind == TypePointer && t.ElementType != nil {
		return t.ElementType.root().IsError
	}
	return t.root().IsError
}

// root follows a chain of aliases (TYPE A = B) to the type they all name.
func (t *Type) root() *Type {
	for i := 0; t != nil && t.AliasOf != nil && i < 32; i++ {
		t = t.AliasOf
	}
	return t
}

// Predefined types
var (
	IntegerType = &Type{Kind: TypeInteger, Name: "INTEGER"}
	LongType    = &Type{Kind: TypeLong, Name: "LONG"}
	SingleType  = &Type{Kind: TypeSingle, Name: "SINGLE"}
	DoubleType  = &Type{Kind: TypeDouble, Name: "DOUBLE"}
	StringType  = &Type{Kind: TypeString, Name: "STRING"}
	BooleanType = &Type{Kind: TypeBoolean, Name: "BOOLEAN"}
	JSONType    = &Type{Kind: TypeJSON, Name: "JSON"}
	BytesType   = &Type{Kind: TypeBytes, Name: "BYTES"}
	VoidType    = &Type{Kind: TypeVoid, Name: "VOID"}
	AnyType     = &Type{Kind: TypeAny, Name: "ANY"}
	ErrorType   = &Type{Kind: TypeError, Name: "ERROR"}

	// Go's sized numbers. They behave as integers in DBasic; the code
	// generator converts between them and INTEGER where the two meet.
	ByteType = &Type{Kind: TypeInteger, Name: "BYTE", GoName: "byte"}
	RuneType = &Type{Kind: TypeInteger, Name: "RUNE", GoName: "rune"}
)

// sizedTypes are the Go number types that have no classic BASIC name.
var sizedTypes = map[string]*Type{
	"BYTE":    ByteType,
	"UINT8":   {Kind: TypeInteger, Name: "UINT8", GoName: "uint8"},
	"RUNE":    RuneType,
	"INT8":    {Kind: TypeInteger, Name: "INT8", GoName: "int8"},
	"INT16":   {Kind: TypeInteger, Name: "INT16", GoName: "int16"},
	"INT32":   {Kind: TypeInteger, Name: "INT32", GoName: "int32"},
	"UINT":    {Kind: TypeInteger, Name: "UINT", GoName: "uint"},
	"UINT16":  {Kind: TypeInteger, Name: "UINT16", GoName: "uint16"},
	"UINT32":  {Kind: TypeInteger, Name: "UINT32", GoName: "uint32"},
	"UINT64":  {Kind: TypeInteger, Name: "UINT64", GoName: "uint64"},
	"UINTPTR": {Kind: TypeInteger, Name: "UINTPTR", GoName: "uintptr"},
}

// Complex128Type and Complex64Type are Go's complex numbers. The analyzer
// treats them as it treats a type from a Go package -- arithmetic on them is
// left for Go to check -- so they are "external" types that happen to have
// a Go name of their own.
var (
	Complex128Type = &Type{Kind: TypeExternal, Name: "COMPLEX128", GoName: "complex128"}
	Complex64Type  = &Type{Kind: TypeExternal, Name: "COMPLEX64", GoName: "complex64"}
)

// IsComplex reports whether t is one of Go's complex number types.
func (t *Type) IsComplex() bool {
	return t == Complex128Type || t == Complex64Type
}

// IsCoreTypeName reports whether name is one of DBasic's own type words,
// which a program cannot redefine. The Go-flavoured names (BYTE, INT64,
// UINT16 ...) are not core: a program's own TYPE of that name comes first.
func IsCoreTypeName(name string) bool {
	switch strings.ToUpper(name) {
	case "INTEGER", "LONG", "SINGLE", "DOUBLE", "STRING", "BOOLEAN", "JSON",
		"BYTES", "BSTRING", "VOID", "ANY", "ERROR":
		return true
	}
	return false
}

// NumGoName returns the Go type of a numeric type ("int", "float64",
// "byte" ...), or "" if the type is not a number.
func NumGoName(t *Type) string {
	if t == nil {
		return ""
	}
	if t.GoName != "" {
		return t.GoName
	}

	switch t.Kind {
	case TypeInteger:
		return "int"
	case TypeLong:
		return "int64"
	case TypeSingle:
		return "float32"
	case TypeDouble:
		return "float64"
	}
	return ""
}

// TypeFromName returns a Type for the given type name
func TypeFromName(name string) *Type {
	switch strings.ToUpper(name) {
	case "INTEGER":
		return IntegerType
	case "LONG":
		return LongType
	case "SINGLE":
		return SingleType
	case "DOUBLE":
		return DoubleType
	case "STRING":
		return StringType
	case "BOOLEAN":
		return BooleanType
	case "JSON":
		return JSONType
	case "BYTES", "BSTRING":
		return BytesType
	case "VOID":
		return VoidType
	case "ANY":
		return AnyType
	case "ERROR":
		return ErrorType
	case "INT":
		return IntegerType
	case "INT64":
		return LongType
	case "FLOAT32":
		return SingleType
	case "FLOAT64":
		return DoubleType
	case "COMPLEX128":
		return Complex128Type
	case "COMPLEX64":
		return Complex64Type
	default:
		if t, ok := sizedTypes[strings.ToUpper(name)]; ok {
			return t
		}
		return nil
	}
}

// NewPointerType creates a new pointer type
func NewPointerType(elem *Type) *Type {
	return &Type{
		Kind:        TypePointer,
		Name:        "POINTER TO " + elem.String(),
		ElementType: elem,
	}
}

// NewChannelType creates a new channel type
func NewChannelType(elem *Type) *Type {
	return &Type{
		Kind:        TypeChannel,
		Name:        "CHAN OF " + elem.String(),
		ElementType: elem,
	}
}

// NewArrayType creates a new array type
func NewArrayType(elem *Type, size int) *Type {
	return &Type{
		Kind:        TypeArray,
		Name:        fmt.Sprintf("%s(%d)", elem.String(), size),
		ElementType: elem,
		ArraySize:   size,
	}
}

// NewSliceType creates a new slice type (dynamic array)
func NewSliceType(elem *Type) *Type {
	return &Type{
		Kind:        TypeSlice,
		Name:        elem.String() + "()",
		ElementType: elem,
		ArraySize:   -1,
	}
}

// NewMapType creates a new map type (MAP OF K TO V).
func NewMapType(key, value *Type) *Type {
	return &Type{
		Kind:        TypeMap,
		Name:        "MAP OF " + key.String() + " TO " + value.String(),
		KeyType:     key,
		ElementType: value,
	}
}

// NewFunctionType creates a new function type
func NewFunctionType(params []*Type, returns []*Type) *Type {
	return &Type{
		Kind:        TypeFunction,
		ParamTypes:  params,
		ReturnTypes: returns,
	}
}

// NewVariadicFunctionType creates a new variadic function type
// Variadic functions accept their defined params plus any additional arguments
func NewVariadicFunctionType(params []*Type, returns []*Type) *Type {
	return &Type{
		Kind:        TypeFunction,
		ParamTypes:  params,
		ReturnTypes: returns,
		Variadic:    true,
	}
}

// NewVariadicSubType creates a new variadic sub type (no return)
func NewVariadicSubType(params []*Type) *Type {
	return &Type{
		Kind:       TypeSub,
		ParamTypes: params,
		Variadic:   true,
	}
}

// NewSubType creates a new sub type (no return)
func NewSubType(params []*Type) *Type {
	return &Type{
		Kind:       TypeSub,
		ParamTypes: params,
	}
}

// NewStructType creates a new struct type
func NewStructType(name string, fields []*StructField) *Type {
	return &Type{
		Kind:   TypeStruct,
		Name:   name,
		Fields: fields,
	}
}

// NewExternalType creates a new external Go type
func NewExternalType(alias, typeName, packagePath string) *Type {
	return &Type{
		Kind:         TypeExternal,
		Name:         alias + "." + typeName,
		PackageAlias: alias,
		PackagePath:  packagePath,
	}
}

// TypeRegistry holds user-defined types
type TypeRegistry struct {
	types map[string]*Type
}

// NewTypeRegistry creates a new type registry
func NewTypeRegistry() *TypeRegistry {
	return &TypeRegistry{
		types: make(map[string]*Type),
	}
}

// Register adds a type to the registry
func (r *TypeRegistry) Register(name string, t *Type) {
	r.types[strings.ToUpper(name)] = t
}

// Lookup finds a type by name
func (r *TypeRegistry) Lookup(name string) *Type {
	return r.types[strings.ToUpper(name)]
}

// All returns all registered types
func (r *TypeRegistry) All() map[string]*Type {
	return r.types
}

// String returns the string representation of the type
func (t *Type) String() string {
	if t == nil {
		return "UNKNOWN"
	}

	switch t.Kind {
	case TypePointer:
		return "POINTER TO " + t.ElementType.String()
	case TypeChannel:
		return "CHAN OF " + t.ElementType.String()
	case TypeArray:
		return fmt.Sprintf("%s(%d)", t.ElementType.String(), t.ArraySize)
	case TypeSlice:
		return t.ElementType.String() + "()"
	case TypeFunction:
		var params, rets []string
		for _, p := range t.ParamTypes {
			params = append(params, p.String())
		}
		for _, r := range t.ReturnTypes {
			rets = append(rets, r.String())
		}
		return fmt.Sprintf("FUNCTION(%s) AS (%s)", strings.Join(params, ", "), strings.Join(rets, ", "))
	case TypeSub:
		var params []string
		for _, p := range t.ParamTypes {
			params = append(params, p.String())
		}
		return fmt.Sprintf("SUB(%s)", strings.Join(params, ", "))
	case TypeStruct:
		if t.Name == "" {
			return "TYPE{...}"
		}
		return t.Name
	default:
		return t.Name
	}
}

// GoType returns the Go type equivalent
func (t *Type) GoType() string {
	if t == nil {
		return "interface{}"
	}
	// BYTE, UINT16 and the like carry their exact Go name.
	if t.GoName != "" && t.Kind != TypeStruct {
		return t.GoName
	}

	switch t.Kind {
	case TypeInteger:
		return "int"
	case TypeLong:
		return "int64"
	case TypeSingle:
		return "float32"
	case TypeDouble:
		return "float64"
	case TypeString:
		return "string"
	case TypeBoolean:
		return "bool"
	case TypeJSON:
		return "map[string]interface{}"
	case TypeBytes:
		return "[]byte"
	case TypePointer:
		return "*" + t.ElementType.GoType()
	case TypeChannel:
		return "chan " + t.ElementType.GoType()
	case TypeArray:
		return fmt.Sprintf("[%d]%s", t.ArraySize, t.ElementType.GoType())
	case TypeSlice:
		return "[]" + t.ElementType.GoType()
	case TypeVoid:
		return ""
	case TypeAny:
		return "interface{}"
	case TypeError:
		return "error"
	case TypeStruct:
		return t.Name
	case TypeExternal:
		return t.Name // e.g., "tea.Cmd"
	default:
		return "interface{}"
	}
}

// IsNumeric returns true if the type is numeric
func (t *Type) IsNumeric() bool {
	switch t.Kind {
	case TypeInteger, TypeLong, TypeSingle, TypeDouble:
		return true
	}
	return false
}

// IsInteger returns true if the type is an integer type
func (t *Type) IsInteger() bool {
	return t.Kind == TypeInteger || t.Kind == TypeLong
}

// IsFloat returns true if the type is a floating-point type
func (t *Type) IsFloat() bool {
	return t.Kind == TypeSingle || t.Kind == TypeDouble
}

// IsCompatibleWith checks if this type is compatible with another
func (t *Type) IsCompatibleWith(other *Type) bool {
	if t == nil || other == nil {
		return false
	}

	// A type with an Error method is an ERROR.
	if t.Kind == TypeError && other.implementsError() {
		return true
	}
	// A SUB is a function that returns nothing, however the type was arrived at.
	if (t.Kind == TypeSub && other.Kind == TypeFunction && len(other.ReturnTypes) == 0) ||
		(t.Kind == TypeFunction && other.Kind == TypeSub && len(t.ReturnTypes) == 0) {
		return true
	}

	// Same type
	if t.Kind == other.Kind {
		if t.Kind == TypePointer || t.Kind == TypeChannel {
			return t.ElementType.IsCompatibleWith(other.ElementType)
		}
		if t.Kind == TypeArray || t.Kind == TypeSlice {
			return t.ElementType.IsCompatibleWith(other.ElementType)
		}
		if t.Kind == TypeMap {
			return t.KeyType.IsCompatibleWith(other.KeyType) &&
				t.ElementType.IsCompatibleWith(other.ElementType)
		}
		return true
	}

	// Numeric promotion
	if t.IsNumeric() && other.IsNumeric() {
		return true
	}

	// BYTES and a list of BYTE are the same thing in Go ([]byte).
	if isByteList(t) && isByteList(other) {
		return true
	}

	// Any type is compatible with everything
	if t.Kind == TypeAny || other.Kind == TypeAny {
		return true
	}

	// External Go types cross the type-system boundary — DBasic cannot see
	// Go package metadata, so trust the user. Real mismatches surface when
	// `go build` runs the generated code (with //line directives the error
	// is reported against the original .dbas source).
	if t.Kind == TypeExternal || other.Kind == TypeExternal {
		return true
	}
	if t.Kind == TypePointer && t.ElementType != nil && t.ElementType.Kind == TypeExternal {
		return true
	}
	if other.Kind == TypePointer && other.ElementType != nil && other.ElementType.Kind == TypeExternal {
		return true
	}

	return false
}

func isByteList(t *Type) bool {
	if t.Kind == TypeBytes {
		return true
	}
	if (t.Kind == TypeSlice || t.Kind == TypeArray) && t.ElementType != nil {
		name := NumGoName(t.ElementType)
		return t.ElementType.Kind == TypeInteger && (name == "byte" || name == "uint8")
	}
	return false
}

// PromoteNumeric returns the promoted type for numeric operations
func PromoteNumeric(t1, t2 *Type) *Type {
	if !t1.IsNumeric() || !t2.IsNumeric() {
		return nil
	}

	// Two numbers of the very same Go type stay that type (two BYTEs, two
	// of a program's own TYPE Celsius AS DOUBLE).
	if NumGoName(t1) == NumGoName(t2) {
		return t1
	}

	// If either is double, result is double
	if t1.Kind == TypeDouble || t2.Kind == TypeDouble {
		return DoubleType
	}

	// If either is single, result is single
	if t1.Kind == TypeSingle || t2.Kind == TypeSingle {
		return SingleType
	}

	// Two whole numbers of the very same Go type stay that type.
	if NumGoName(t1) == NumGoName(t2) {
		return t1
	}

	// If either is long, result is long
	if t1.Kind == TypeLong || t2.Kind == TypeLong {
		return LongType
	}

	// Otherwise (INTEGER with BYTE, UINT16 with INT32 ...) meet at INTEGER.
	return IntegerType
}

// DefaultValue returns the default value expression for a type
func (t *Type) DefaultValue() string {
	switch t.Kind {
	case TypeInteger, TypeLong:
		return "0"
	case TypeSingle, TypeDouble:
		return "0.0"
	case TypeString:
		return `""`
	case TypeBoolean:
		return "false"
	case TypeJSON:
		return "make(map[string]interface{})"
	case TypeBytes:
		return "nil"
	case TypePointer:
		return "nil"
	case TypeChannel:
		return "nil"
	case TypeSlice:
		return "nil"
	case TypeMap:
		return "nil"
	default:
		return "nil"
	}
}
