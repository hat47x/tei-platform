# Orders notebook

A trial analysis: read the orders, keep the large ones, aggregate by region, and
draw one figure. The prose is kept in the HTML report; only the `tei` cell runs.

```tei
orders = load("orders.csv")
big = filter(orders, amount > 50)
count(big)
total = sum(orders, amount)
total
by_region = summarize(orders, region, sum(amount) as revenue, count() as n, avg(amount) as mean)
by_region
chart(by_region, kind="bar", x="region", y="revenue", title="Revenue by region")
chart(orders, kind="scatter", x="qty", y="amount", series="region", title="Amount vs quantity")
expect(sum(by_region, revenue), 505, "aggregate keeps the total")
```
