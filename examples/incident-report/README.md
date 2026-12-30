# Synthetic incident report

This demonstration contains entirely fictional telemetry and no real incident or customer data.

From the repository root, with an xshr server configured:

```sh
xshr publish examples/incident-report --entry index.html --template report --style light --ttl 1d
```

The report includes metrics, a local ECharts series, a filterable sortable evidence table, a timeline and expandable follow-up actions.
