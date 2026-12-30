namespace demo

data Metric
  attribute amount std.decimal
  attribute limit std.decimal
  attribute code std.text

data Batch
  attribute batch_id std.integer
  relation metrics to demo.metric many

operator demo.sum_at_most
  takes amount: number of each row absent as zero
  takes limit: number
  refutes on some rows

implement demo.sum_at_most use tei.number.sum-at-most

operator demo.mean_at_most
  takes amount: number of each row
  takes limit: number
  refutes on some rows

implement demo.mean_at_most use tei.number.mean-at-most

operator demo.distinct_at_most
  takes value: any of each row
  takes limit: number
  refutes on some rows

implement demo.distinct_at_most use tei.any.distinct-at-most

operator demo.codes_non_empty
  takes value: text of each row
  refutes on some rows

implement demo.codes_non_empty use tei.text.every-non-empty

rule demo.metric.total_at_most
  demo.metric.amount is demo.sum_at_most limit: demo.metric.limit per demo.batch.metrics

rule demo.metric.mean_at_most
  demo.metric.amount is demo.mean_at_most limit: demo.metric.limit per demo.batch.metrics

rule demo.metric.codes_at_most
  demo.metric.code is demo.distinct_at_most limit: demo.metric.limit per demo.batch.metrics

rule demo.metric.code_non_empty
  demo.metric.code is demo.codes_non_empty per demo.batch.metrics
