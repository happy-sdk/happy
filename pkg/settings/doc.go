// SPDX-License-Identifier: Apache-2.0
//
// Copyright © 2023 The Happy Authors

// Package settings is like a Swiss Army knife for handling app configurations in Go.
// It's designed to make your life easier when dealing with all sorts of settings -
// think of it as your go-to toolkit for configuration management.
//
// Here's the lowdown on what this package brings to the table:
//   - Marshaller and Unmarshaller: These interfaces are your friends for transforming
//     settings to and from byte slices. They're super handy for storage or network transmission.
//   - String, Bool, Int, Uint etc.: Meet the fundamental building blocks for your settings.
//   - Blueprint: This is the brains of the operation. It lets you define and manage
//     settings schemas, validate inputs, and even extend configurations with more settings.
//   - Schema: This is the blueprint's state. It's a collection of settings that can be compiled
//     into a schema to store schema version. It also provides a way to create profiles.
//   - Profile: Think of it as your settings' memory. It keeps track of user preferences
//     and application settings, making sure everything's in place and up-to-date.
//   - Preferences: This is the profile's state. It's a collection of settings that can be
//     compiled into a profile to store user preferences.
//   - Struct tags: see below.
//   - Reflective Magic: We use reflection (responsibly!) to dynamically handle fields in
//     your structs. This means less boilerplate and more action.
//
// The rest of this documentation is the model of structured settings (lists,
// objects, typed preferences, decoding from a parsed tree, layering) as it is
// implemented; the section "Deviations from the approved design" lists where it
// differs from what was first written down. Each decision is recorded with the
// alternatives that were not chosen, so a later change can see what was
// weighed. Runnable examples: ExampleList, ExampleSchema_Decode,
// ExampleSchema_Decode_errors, ExampleSchema_LayeredProfile and
// ExamplePreferences.
//
// # Value model
//
// A scalar setting holds its value as a string inside a vars.Variable.
// Preferences holds a typed value per key: a string, or a Tree for a structured
// value. Three kinds of value exist in the model:
//
//   - Scalar: String, Bool, Int, Uint, Duration and the other fields that
//     implement the Setting interface. A scalar is stored and validated as its
//     canonical string form. Unchanged.
//   - List: an ordered sequence of values of one type. The existing StringSlice
//     is a list of strings (entries joined by the unit separator \x1f when held
//     as one string), and so is List[T], below.
//   - Object: an ordered set of named fields, each a scalar, a list or an
//     object. An object is a struct described by the same tags as a
//     group; it is the item type of a List[T].
//
// A structured value is held as a normalized value tree (type Tree: string,
// bool, signed and unsigned integers and floats as decoded, list, object) next
// to the string form used by scalars. The new kinds (KindList, KindObject) use
// a constant range separate from
// the vars.Kind numbering that KindStringSlice and KindSettings borrow, so no
// existing switch on Kind changes meaning. Values returned to callers are
// copies, never aliases of internal state.
//
// # List[T]
//
// List[T] is a field type like String. It implements SettingKind,
// MarshalSetting and UnmarshalSetting, so the existing rule that a field must
// implement a setting type keeps applying. T is either:
//
//   - a struct whose fields are ordinary setting types with the ordinary tags;
//     the list is a list of objects. Fields of T may be lists and groups
//     (rule below limits lists of the same type); or
//   - a scalar setting type, for example List[settings.String]. A scalar list
//     has the same config add and remove ergonomics as an object list.
//
// The end goal is that List[T] replaces StringSlice. StringSlice stays
// unchanged in this design, is not deprecated, and gains decoding from a parsed
// tree. Deprecating it is a later goal, after scalar List[T] has proved itself.
//
//	type Rule struct {
//		Name    settings.String `key:"name" id:"true" desc:"rule name"`
//		Version settings.String `key:"version" default:"latest"`
//	}
//
//	type Deps struct {
//		Rules settings.List[Rule] `key:"rules"`
//	}
//
// Decision (list declaration): a generic List[T] field. Not chosen: a
// non-generic settings.Items with an item tag and a registry of item types; a
// list declared only through Blueprint code.
//
// # Tags
//
// New reads these tags from exported fields of a settings struct:
//
//	key:"name[,save]"   setting key; defaults to the field name converted to
//	                    snake_case: an underscore goes before each word start, and
//	                    an acronym stays one word (ServerName -> server_name,
//	                    HTTPPort -> http_port, UserID -> user_id, URL -> url).
//	                    ",save" persists the value in user preferences.
//	default:"value"     default value as string. Bool settings may only default to false.
//	desc:"text"         English description.
//	required:"bool"     the setting must not be empty once defaults and preferences
//	                    are applied, otherwise the profile fails to load with
//	                    ErrProfile. Required when the tag is present and "" or
//	                    "true"; not required when absent or any other value.
//	mutation:"mode"     "once" (settable once), "mutable" (changeable). Otherwise
//	                    the setting is immutable, or "once" when persisted via ",save".
//	secret:"true"       marks the value as secret.
//	i18n:"true"         marks description as translatable.
//
// Fields that implement Settings are treated as nested groups.
//
// List tags (implemented; the schema stays one tag language):
//
//	id:"true"           on one field of an item type: the field that identifies an
//	                    item. Exactly one per item type; its value must be unique
//	                    within a list and is required. Required for a list of
//	                    objects; a scalar list needs none (the value is its own id).
//	merge:"mode"        "replace" (default) or "union", on a list of plain values
//	                    (StringSlice, scalar List[T]). See Layering.
//
// Meaning of the existing tags on structured values:
//
//   - key: names a field inside an item the same way it names a setting.
//   - default: only for scalar fields, including scalar fields of an item. It is
//     the value of the field in an item that does not give one. There is no tag
//     form for the default of a whole list or object; see below.
//   - desc, i18n: describe the list as a whole, or one item field. config --help
//     shows both.
//   - required: on an item field, it must be non-empty in every item. On a list,
//     the list must hold at least one item after layering.
//   - mutation: on a list it applies to the list as a whole (adding and
//     removing items). On an item field it applies to that field of an item;
//     "once" means settable when the item is added, then fixed.
//   - secret: on an item field, that field is masked wherever values are shown.
//     On a list, every field of every item is.
//
// Decision (item identity): a tag id:"true" on the item's field. Not chosen: a
// tag on the list field naming the item field; both forms, with the list tag
// overriding.
//
// Decision (default of a list or object): defaults only from Go, through the
// initial value of the struct field or Blueprint.SetDefault. Not chosen: JSON
// in the default tag (the planner's recommendation); no list defaults at all.
// The owner's rule: defaults of a whole list come from Go only.
//
// # Nested groups, objects and Blueprint.Extend
//
// A nested group is a field whose type implements Settings. It is flattened into
// the schema with dotted keys (git.remote.name). Groups are unchanged.
//
// An object (the item type of a List[T]) is described by the same tags
// as a group, but it is not part of the dotted key space. Its fields are
// addressed by selector from the list, key[id].field (rules[acme/x].version),
// never by a dotted key. So the list is one spec in Schema, carrying an item
// schema; items never become separate keys of Schema.
//
// Blueprint.Extend treats a list field as a normal spec: extending a group or
// the root with a settings struct that has list fields uses the existing
// merge and Extend paths. Collision rules are unchanged: the same key is an
// error and a failed extension leaves the blueprint unchanged. The item schema
// belongs to the spec and is not merged across extensions: two extensions
// cannot add fields to one item type.
//
// Rule (item nesting): an item type may not contain a list of its own type,
// directly or through another item type. Declaring one is an error naming the
// field, raised when the blueprint is built. Nested groups and
// lists of other item types inside an item are allowed. Decision: no. Not
// chosen: recursive item types.
//
// # Item shorthand
//
// Where an item is expected, a bare scalar stands for the item with only its
// id field set and every other field at its default:
//
//	rules: [acme/x, {name: acme/y, version: v1.2.0}]
//
// is two items. The shorthand exists only when decoding a tree and in config
// add with one argument; saved preferences and Profile always hold full items.
// An item type whose id field is not a scalar cannot be written as a bare
// scalar. Decision: yes. Not chosen: an item is always an object.
//
// # Typed preferences and the saved format
//
// Today Preferences is saved as a gob encoded []string of "key=value" entries
// plus a "version=<schema version>" entry (format 1). It can hold only strings.
//
// Format 2 (written by Preferences.GobEncode since this version): the bytes
// "\x00happy-preferences\n", one byte with the format number (2), then a gob
// encoded struct. The marker starts with a zero byte, which a gob stream never
// starts with, so the loader tells the formats apart by the first bytes and
// never by trying decodes. The struct
// holds the format number, the schema version and the entries, each entry a
// key and a typed value: a string for a scalar, a value tree for a structured
// value. Rules:
//
//   - The loader reads format 1 as a fallback. The value is held as typed
//     preferences in memory; the file is rewritten in format 2 only when
//     preferences are saved. Loading alone never writes.
//   - A file with a marker for a format number the code does not know is an
//     error naming the number. It is never read as format 1.
//   - An empty file loads as empty preferences, as today.
//   - Older binaries cannot read format 2 files: they fail to decode them. This
//     is intended (owner decision): an application that writes the format reads
//     it, and a file written by a newer version must not be opened by an older
//     binary of the same application.
//   - The format number and the schema version are different things. The
//     schema version (Schema.Profile checks it) changes when the application's
//     keys change; the format number changes when this encoding changes. The
//     schema version stays in the file in both formats.
//   - Migration rule: preferences keep loading across a format change. A change
//     of the encoding adds a format number and a reader for the old numbers;
//     it never edits a reader that has shipped. A test loads a file written by
//     the previous version (kept in testdata) and checks the values.
//
// Preferences.Set(key, string) stores a string. SetValue(key, any) stores a
// typed value (converted with NewTree) and Value(key) returns it as a Tree.
// Profile.Preferences saves scalar settings as strings, as before, and list
// settings as value trees; a profile loads a list from either a tree or the
// canonical JSON text of format 1.
//
// Errors of a damaged file wrap ErrPreferences and say what was wrong: a
// truncated marker, an unknown format number, a body that does not decode, a
// missing or invalid schema version, an empty or duplicate key, a value of an
// unknown kind. A file that stops inside the gob body is never read as empty.
//
// Decision (saved format): a new gob struct with typed values, old format read
// as fallback and migrated on save, detected by a leading marker. Not chosen:
// the same gob []string container with a format marker and structured values
// as JSON text (it kept old binaries readable; rejected because new files only
// need the application that wrote them); switching the saved file to JSON (it
// changes the file that the initializer and every application use).
//
// # Decoding from a parsed tree
//
// This package does not parse files and imports no YAML or JSON parser beyond
// the standard library. The caller parses and hands over a tree:
//
//	func (s *Schema) Decode(tree map[string]any) (*Preferences, error)
//
// Accepted tree: map[string]any, and map[any]any with string keys; []any;
// string, bool, and every Go integer and float type. nil is an error naming the
// key, and so is a map key that is not a string. The trees of
// encoding/json and of the YAML libraries are both accepted.
//
//   - Nested maps follow groups: git: {remote: {name: x}} is the key
//     git.remote.name. A dotted key at the top is accepted as the flattened
//     form is today, so existing files keep loading.
//   - A list setting takes a list; an item takes a map, or a bare scalar
//     (shorthand above).
//   - Scalars are converted to the canonical string form the existing kinds
//     parse, so flat settings are validated by the same code as today. A number
//     is not coerced into a string setting except where the flattened form
//     already did; a version-like value written unquoted in a string field is a
//     wrong-type error naming the key (key "mode": want string, got float64; the error adds a hint to quote the value).
//     The owner has not ruled on this detail; it is the strict reading and is
//     pinned by tests.
//
// Errors wrap ErrProfile and name the key path and what was wrong:
//
//	unknown key "deps.go.lates" (known: ...)
//	key "deps.go.latest[1]": want string, got list
//	key "deps.rules[acme/x].version": want string, got map
//	key "deps.rules[2]": item has no id field "name"
//	key "deps.rules[acme/x]": duplicate id
//	key "git.1": map key is not a string
//
// The first error aborts the decode; the preferences are unchanged. The
// unknown key text changes from "preferences provided key(x) not found" to the
// form above; the wrapped error stays.
//
// Decision (decode name): Schema.Decode(tree) as a public method: yes.
// Not chosen: leaving the name to the owner.
//
// # Layering and provenance
//
// Schema.Profile(name, prefs) stays and builds a profile from one source.
// Schema.LayeredProfile(name, sources ...Source) takes
// Source{Name string; Preferences *Preferences}. The defaults of the schema are
// implicitly the first source, named "default". Sources are ordered from lowest
// to highest priority (default, base, project). Merge per key:
//
//   - scalar: the last source that sets the key wins;
//   - object: per field, each field by its own rule;
//   - list of objects: items are matched by their id field. A matched item is
//     merged as an object; an item only one source has is kept; the order is
//     the order of the lowest source that has the item, then new items in
//     source order;
//   - list of plain values (StringSlice, scalar List[T]): by the merge tag,
//     "replace" (default: the last source that sets the list wins whole) or
//     "union" (values in source order, duplicates dropped).
//
// Provenance: a value knows its source. Setting.Source() is the name of the
// winning source; for a list, items expose Source() and the source of each
// field. Profile.Preferences() writes only values whose winning source is the
// profile's own writable source, so base values are never copied into the
// project file by a set.
//
// The last source is the writable one. Provenance of an item is kept per item
// (the source that defined it) and per top-level field of an item (the source
// that set it; a field no source set comes from "default"). A profile made by
// Schema.Profile has one source named after the profile, and a saved list
// replaces the default list whole.
//
// Removal: no source can remove an item that a lower source defined. A higher
// source can only change its fields. This is deliberate for this goal, so
// that the merge is a union by id and has no tombstone in the saved format.
//
// Decision (merge of lists of objects): by the id field; objects per field.
//
// Decision (merge of plain lists): a per-setting tag merge:"union"|"replace",
// default replace; lists of objects always merge by id. Not chosen: the later
// source always replaces; union always.
//
// Decision (removal): none in this goal. Not chosen: a remove:true marker on an
// item (it reserves the key remove in every item type for good); replace:true
// on the list.
//
// Decision (string lists): StringSlice stays unchanged and is not deprecated
// now; the end goal is that List[T] replaces it. Not chosen: make StringSlice an
// alias of a list of strings now (changes the stored form and costs a
// migration); deprecate it now (there is no equal replacement yet).
//
// # Addressing in the config command
//
// A list item is addressed as key[id] and a field of it as key[id].field.
// remove takes key[id].
//
// Decision (selector): key[id].field. Not chosen: key.id.field (ambiguous for
// ids that contain dots); separate --item and --field flags.
//
// Decision (add arguments): the fields of a new item are given as repeated
// field=value arguments to add. Not chosen: one JSON argument; both forms.
//
// The command lives in sdk/cli/cmd/config and uses Profile.SetItemField,
// Profile.AddItem and Profile.RemoveItem.
//
// # Deviations from the approved design
//
//   - Provenance of item fields: Schema.Decode fills the defaults of an item's
//     fields, so a field of an item that a source defined is attributed to that
//     source even when the source did not write it. Item.FieldSource reports
//     "default" only for fields of an item that comes from the schema defaults.
//   - Item fields are as immutable as their mutation tag says: AddItem and
//     SetItemField on a field without mutation:"mutable" or "once" fail with
//     "field is immutable", the same rule as a scalar setting.
//   - An unquoted number in a string field is a wrong-type error; the design
//     left this open (see Decoding).
//   - Tree.MarshalJSON uses encoding/json/jsontext from the standard library;
//     no parser outside it is imported.
//
// # Compatibility
//
// The design is additive: existing flat keys keep names, values and behaviour;
// StringSlice, Preferences.Set, Profile.Set and Setting.Value keep working.
// Preferences saved by the current version keep loading. The exception is
// the change of the unknown key error text, above.
package settings
