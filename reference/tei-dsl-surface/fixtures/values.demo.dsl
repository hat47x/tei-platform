namespace demo

data Item
  attribute note std.text
  attribute flag std.boolean

data Draft
  attribute note std.text

data Order
  attribute order_id std.integer
  relation items to demo.item many
  relation drafts to demo.draft many

operator demo.is_absent
  takes value: presence

implement demo.is_absent use tei.presence.is-absent

operator demo.every_present
  takes value: presence of each row
  refutes on some rows

implement demo.every_present use tei.presence.every-present

operator demo.some_absent
  takes value: presence of each row
  confirms on some rows

implement demo.some_absent use tei.presence.some-absent

operator demo.every_absent
  takes value: presence of each row

implement demo.every_absent use tei.presence.every-absent

operator demo.is_true
  takes value: truth

implement demo.is_true use tei.truth.is-true

operator demo.every_true
  takes value: truth of each row
  refutes on some rows

implement demo.every_true use tei.truth.every-is-true

operator demo.some_false
  takes value: truth of each row
  confirms on some rows

implement demo.some_false use tei.truth.some-is-false

rule demo.item.note_absent
  demo.item.note is demo.is_absent

rule demo.item.note_all_present
  demo.item.note is demo.every_present per demo.order.items

rule demo.item.note_some_absent
  demo.item.note is demo.some_absent per demo.order.items

rule demo.item.flag_true
  demo.item.flag is demo.is_true

rule demo.item.flag_all_true
  demo.item.flag is demo.every_true per demo.order.items

rule demo.item.flag_some_false
  demo.item.flag is demo.some_false per demo.order.items

rule demo.draft.note_all_absent
  demo.draft.note is demo.every_absent per demo.order.drafts
