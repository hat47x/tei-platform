namespace demo

type Grade from std.text values "A" "B"

macro defline
  params target
  template
    data $target
      attribute qty std.decimal
      attribute cap std.decimal

defline Line

data Ticket
  attribute id std.integer
  attribute code demo.grade
  attribute qty std.decimal
  attribute cap std.decimal
  attribute note std.text
  attribute flag std.boolean
  attribute shipped std.date
  attribute cutoff std.date
  relation lines to demo.line many

operator demo.at_most
  takes value: number
  takes limit: number

implement demo.at_most use tei.number.at-most

operator demo.note_at_most
  takes value: text
  takes limit: number

implement demo.note_at_most use tei.text.at-most-length

operator demo.flag_false
  takes value: truth

implement demo.flag_false use tei.truth.is-false

operator demo.shipped_not_after
  takes value: date
  takes cutoff: date

implement demo.shipped_not_after use tei.day.not-after

operator demo.lines_present
  takes value: presence of each row

implement demo.lines_present use tei.presence.every-present

operator demo.lines_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows

implement demo.lines_at_most use tei.number.every-at-most

rule demo.ticket.qty_at_most
  demo.ticket.qty is demo.at_most limit: demo.ticket.cap

rule demo.ticket.note_short
  demo.ticket.note is demo.note_at_most limit: 8

rule demo.ticket.flag_false
  demo.ticket.flag is demo.flag_false

rule demo.ticket.shipped_not_after
  demo.ticket.shipped is demo.shipped_not_after cutoff: demo.ticket.cutoff

rule demo.line.qty_present
  demo.line.qty is demo.lines_present per demo.ticket.lines

rule demo.line.qty_at_most
  demo.line.qty is demo.lines_at_most limit: demo.line.cap per demo.ticket.lines
