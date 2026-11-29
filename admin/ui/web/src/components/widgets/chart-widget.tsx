import {
  LineChart,
  Line,
  AreaChart,
  Area,
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
  Legend,
} from "recharts";
import { Card, CardContent, CardHeader, CardTitle } from "../ui/card";
import {
  chartColor,
  axisProps,
  gridProps,
  ChartTooltip,
  CHART_MIN_HEIGHT,
} from "../../lib/chart-theme";

interface SeriesConfig {
  key: string;
  color?: string;
  name: string;
}

interface ChartWidgetProps {
  title: string;
  data: Record<string, unknown>[];
  dataKey?: string;
  xAxisKey?: string;
  lines?: SeriesConfig[];
  areas?: SeriesConfig[];
  bars?: SeriesConfig[];
  type?: "line" | "area" | "bar";
  height?: number;
  showLegend?: boolean;
  showGrid?: boolean;
  format?: "currency" | "number" | "percent" | "none";
}

const SINGLE_SERIES_COLOR = "hsl(var(--primary))";

const workbenchGridProps = {
  ...gridProps,
  stroke: "hsl(var(--border))",
};

const workbenchAxisProps = {
  ...axisProps,
  stroke: "hsl(var(--muted-foreground))",
  tick: {
    fill: "hsl(var(--muted-foreground))",
    fontSize: 12,
    fontFamily: "var(--font-mono)",
  },
};

function resolveSeriesColor(
  explicitColor: string | undefined,
  index: number,
  isSingleSeries: boolean
): string {
  if (explicitColor) return explicitColor;
  return isSingleSeries ? SINGLE_SERIES_COLOR : chartColor(index);
}

function renderLegendLabel(value: string) {
  return <span className="text-meta text-muted-foreground">{value}</span>;
}

export function ChartWidget({
  title,
  data,
  dataKey = "value",
  xAxisKey = "name",
  lines,
  areas,
  bars,
  type = "line",
  height = 300,
  showLegend = true,
  showGrid = true,
  format = "none",
}: ChartWidgetProps) {
  const formatValue = (value: number): string => {
    switch (format) {
      case "currency":
        return new Intl.NumberFormat("en-US", {
          style: "currency",
          currency: "USD",
          minimumFractionDigits: 0,
          maximumFractionDigits: 0,
        }).format(value);
      case "number":
        return new Intl.NumberFormat("en-US").format(value);
      case "percent":
        return `${value.toFixed(1)}%`;
      default:
        return String(value);
    }
  };

  const renderTooltip = (tooltipProps: {
    active?: boolean;
    label?: unknown;
    payload?: ReadonlyArray<{
      name?: unknown;
      value?: unknown;
      color?: string;
    }>;
  }) => {
    const formattedPayload =
      format !== "none" && tooltipProps.payload
        ? tooltipProps.payload.map((entry) => ({
            ...entry,
            value:
              typeof entry.value === "number"
                ? formatValue(entry.value)
                : entry.value,
          }))
        : tooltipProps.payload;

    return <ChartTooltip {...tooltipProps} payload={formattedPayload} />;
  };

  const renderChart = () => {
    const chartProps = {
      data,
      margin: { top: 8, right: 16, left: 0, bottom: 0 },
    };

    switch (type) {
      case "area": {
        const series = areas ?? [{ key: dataKey, name: dataKey }];
        const isSingleSeries = series.length === 1;
        const shouldShowLegend = showLegend && series.length > 1;
        return (
          <AreaChart {...chartProps}>
            {showGrid && <CartesianGrid {...workbenchGridProps} />}
            <XAxis dataKey={xAxisKey} {...workbenchAxisProps} />
            <YAxis
              tickFormatter={format !== "none" ? formatValue : undefined}
              {...workbenchAxisProps}
            />
            <Tooltip
              content={renderTooltip}
              cursor={{ stroke: "hsl(var(--border-strong))" }}
            />
            {shouldShowLegend && <Legend formatter={renderLegendLabel} />}
            {series.map((area, idx) => {
              const color = resolveSeriesColor(area.color, idx, isSingleSeries);
              return (
                <Area
                  key={area.key}
                  type="monotone"
                  dataKey={area.key}
                  stroke={color}
                  strokeWidth={2}
                  fill={color}
                  fillOpacity={0.14}
                  name={area.name}
                />
              );
            })}
          </AreaChart>
        );
      }

      case "bar": {
        const series = bars ?? [{ key: dataKey, name: dataKey }];
        const isSingleSeries = series.length === 1;
        const shouldShowLegend = showLegend && series.length > 1;
        return (
          <BarChart {...chartProps}>
            {showGrid && <CartesianGrid {...workbenchGridProps} />}
            <XAxis dataKey={xAxisKey} {...workbenchAxisProps} />
            <YAxis
              tickFormatter={format !== "none" ? formatValue : undefined}
              {...workbenchAxisProps}
            />
            <Tooltip
              content={renderTooltip}
              cursor={{ fill: "hsl(var(--surface-sunken))" }}
            />
            {shouldShowLegend && <Legend formatter={renderLegendLabel} />}
            {series.map((bar, idx) => {
              const color = resolveSeriesColor(bar.color, idx, isSingleSeries);
              return (
                <Bar
                  key={bar.key}
                  dataKey={bar.key}
                  fill={color}
                  name={bar.name}
                  radius={[4, 4, 0, 0]}
                />
              );
            })}
          </BarChart>
        );
      }

      case "line":
      default: {
        const series = lines ?? [{ key: dataKey, name: dataKey }];
        const isSingleSeries = series.length === 1;
        const shouldShowLegend = showLegend && series.length > 1;
        return (
          <LineChart {...chartProps}>
            {showGrid && <CartesianGrid {...workbenchGridProps} />}
            <XAxis dataKey={xAxisKey} {...workbenchAxisProps} />
            <YAxis
              tickFormatter={format !== "none" ? formatValue : undefined}
              {...workbenchAxisProps}
            />
            <Tooltip
              content={renderTooltip}
              cursor={{ stroke: "hsl(var(--border-strong))" }}
            />
            {shouldShowLegend && <Legend formatter={renderLegendLabel} />}
            {series.map((line, idx) => {
              const color = resolveSeriesColor(line.color, idx, isSingleSeries);
              return (
                <Line
                  key={line.key}
                  type="monotone"
                  dataKey={line.key}
                  stroke={color}
                  strokeWidth={2}
                  dot={false}
                  activeDot={{ r: 4, strokeWidth: 2, fill: color }}
                  name={line.name}
                />
              );
            })}
          </LineChart>
        );
      }
    }
  };

  return (
    <Card className="border-border bg-surface-2">
      <CardHeader className="flex flex-row items-center justify-between border-b border-border px-4 py-3">
        <CardTitle className="text-ui font-semibold text-foreground">
          {title}
        </CardTitle>
      </CardHeader>
      <CardContent className="p-4">
        <div style={{ height: Math.max(height, CHART_MIN_HEIGHT) }}>
          <ResponsiveContainer width="100%" height="100%">
            {renderChart()}
          </ResponsiveContainer>
        </div>
      </CardContent>
    </Card>
  );
}

interface SalesChartProps {
  data?: { date: string; sales: number; orders: number }[];
  height?: number;
}

export function SalesChart({ data, height = 300 }: SalesChartProps) {
  const chartData = data || [
    { date: "Mon", sales: 4000, orders: 24 },
    { date: "Tue", sales: 3000, orders: 18 },
    { date: "Wed", sales: 5000, orders: 32 },
    { date: "Thu", sales: 4500, orders: 28 },
    { date: "Fri", sales: 6000, orders: 42 },
    { date: "Sat", sales: 5500, orders: 38 },
    { date: "Sun", sales: 4800, orders: 31 },
  ];

  return (
    <ChartWidget
      title="Sales & Orders"
      data={chartData}
      xAxisKey="date"
      lines={[
        { key: "sales", color: chartColor(0), name: "Sales ($)" },
        { key: "orders", color: chartColor(1), name: "Orders" },
      ]}
      type="line"
      height={height}
      format="currency"
    />
  );
}

export function RevenueChart({ data, height = 300 }: SalesChartProps) {
  const chartData = data || [
    { date: "Jan", revenue: 125000 },
    { date: "Feb", revenue: 132000 },
    { date: "Mar", revenue: 141000 },
    { date: "Apr", revenue: 138000 },
    { date: "May", revenue: 155000 },
    { date: "Jun", revenue: 172000 },
    { date: "Jul", revenue: 168000 },
  ];

  return (
    <ChartWidget
      title="Revenue Trend"
      data={chartData}
      xAxisKey="date"
      areas={[{ key: "revenue", name: "Revenue" }]}
      type="area"
      height={height}
      format="currency"
    />
  );
}

export function TrafficChart({ data, height = 300 }: SalesChartProps) {
  const chartData = data || [
    { date: "Mon", visitors: 2400, pageViews: 8400 },
    { date: "Tue", visitors: 2100, pageViews: 7200 },
    { date: "Wed", visitors: 2800, pageViews: 9600 },
    { date: "Thu", visitors: 3200, pageViews: 11200 },
    { date: "Fri", visitors: 3600, pageViews: 12800 },
    { date: "Sat", visitors: 2900, pageViews: 9800 },
    { date: "Sun", visitors: 2500, pageViews: 8600 },
  ];

  return (
    <ChartWidget
      title="Traffic Overview"
      data={chartData}
      xAxisKey="date"
      bars={[
        { key: "visitors", color: chartColor(0), name: "Visitors" },
        { key: "pageViews", color: chartColor(1), name: "Page Views" },
      ]}
      type="bar"
      height={height}
    />
  );
}
