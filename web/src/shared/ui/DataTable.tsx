import { Fragment, type MouseEvent, type ReactNode } from "react";
import { NumericText } from "./NumericText";
import styles from "@/shared/styles/page.module.css";

export interface DataColumn {
  key: string;
  header: string;
  /** Optional controls; header remains the plain column name. */
  headerContent?: ReactNode;
  numeric?: boolean;
  /**
   * Aligns the header and its cells to one edge. `end` shares the numeric edge
   * without the numeric font; `start` keeps the numeric font but lets a leading
   * amount column sit flush with the table's left edge.
   */
  align?: "start" | "end";
  /**
   * Leading padding for the header and body cells, for a column that must start
   * where another table starts the same field. Inline so a table's cell padding
   * shorthand does not win.
   */
  padStart?: string;
  /** Keeps timestamps and short codes on one line; the wrapper scrolls instead. */
  nowrap?: boolean;
  /** Explicit column width (e.g. "140px", "20%"). */
  width?: string;
}

function cellClass(column: DataColumn): string | undefined {
  const classes = [
    column.numeric ? styles.numeric : "",
    column.align === "start" ? styles.alignStart : "",
    column.align === "end" ? styles.alignEnd : "",
    column.nowrap ? styles.nowrap : "",
  ].filter(Boolean);
  return classes.length > 0 ? classes.join(" ") : undefined;
}

/** One row; `id` or `key` (when a string) becomes the React key. */
export type DataRow = Record<string, ReactNode>;

export interface DataTableProps {
  /** Accessible name of the table; read by screen readers, not drawn. */
  caption: string;
  columns: DataColumn[];
  rows: DataRow[];
  /** Content shown when there are no rows, saying what would make rows appear. */
  empty?: ReactNode;
  rowClassName?: (row: DataRow) => string | undefined;
  /** Key of the row whose detail is open; `renderDetail` fills a full-width row beneath it. */
  openKey?: string;
  /** Element id of the open detail row, for the toggle's `aria-controls`. */
  detailId?: string;
  renderDetail?: (row: DataRow) => ReactNode;
  /**
   * When set, fills the open row with multiple aligned `<tr>` elements instead
   * of the full-width detail wrapper. The first returned row must use the
   * provided id so the toggle's `aria-controls` still resolves.
   */
  renderDetailRows?: (row: DataRow, detailId?: string) => ReactNode;
  /** Makes the whole row a target for opening its detail, called with the row key; controls inside the row keep their own click. */
  onRowClick?: (key: string) => void;
  /** Defaults to 'auto'; 'fixed' requires content that fits its column widths. */
  tableLayout?: "fixed" | "auto";
  /** Minimum content width; the wrapper scrolls instead of compressing columns. */
  tableMinWidth?: string;
  /**
   * Pins the first column while the wrapper scrolls sideways. Use it on a wide
   * table whose rows are identified by their first cell.
   */
  stickyFirstColumn?: boolean;
  /**
   * Marks the table busy and dims it while a page or refresh is in flight.
   * Rows keep their height, so the table and its footer hold their place.
   */
  busy?: boolean;
}

/** True when a click landed on a control that handles itself, so a row handler should stay quiet. */
export function isOwnControl(target: EventTarget | null): boolean {
  return (
    target instanceof Element &&
    target.closest("button, a, input, select, textarea, label") !== null
  );
}

function rowKey(row: DataRow, index: number): string {
  const candidate = row.id ?? row.key;
  return typeof candidate === "string" || typeof candidate === "number"
    ? String(candidate)
    : String(index);
}

export function DataTable({
  caption,
  columns,
  rows,
  empty = "No rows.",
  rowClassName,
  openKey,
  detailId,
  renderDetail,
  renderDetailRows,
  onRowClick,
  tableLayout,
  tableMinWidth,
  stickyFirstColumn,
  busy,
}: DataTableProps) {
  function rowClick(key: string) {
    return onRowClick
      ? (event: MouseEvent<HTMLTableRowElement>) => {
          if (!isOwnControl(event.target)) {
            onRowClick(key);
          }
        }
      : undefined;
  }
  function rowClasses(row: DataRow): string | undefined {
    const classes = [onRowClick ? styles.clickRow : "", rowClassName?.(row) ?? ""].filter(Boolean);
    return classes.length > 0 ? classes.join(" ") : undefined;
  }
  const isFixed = tableLayout === "fixed";

  return (
    <div className={styles.tableWrap}>
      <table
        className={
          [isFixed ? styles.fixedTable : "", stickyFirstColumn ? styles.stickyFirstColumn : ""]
            .filter(Boolean)
            .join(" ") || undefined
        }
        style={tableMinWidth ? { minWidth: tableMinWidth } : undefined}
        aria-busy={busy || undefined}
      >
        <caption className={styles.srOnly}>{caption}</caption>
        <colgroup>
          {columns.map((column) => (
            <col key={column.key} style={column.width ? { width: column.width } : undefined} />
          ))}
        </colgroup>
        <thead>
          <tr>
            {columns.map((column) => (
              <th
                key={column.key}
                scope="col"
                className={cellClass(column)}
                style={column.padStart ? { paddingInlineStart: column.padStart } : undefined}
                aria-label={column.headerContent ? column.header : undefined}
              >
                {column.headerContent ?? column.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.length === 0 ? (
            <tr>
              <td colSpan={columns.length} className={styles.emptyCell}>
                {empty}
              </td>
            </tr>
          ) : (
            rows.map((row, index) => {
              const key = rowKey(row, index);
              return (
                <Fragment key={key}>
                  <tr className={rowClasses(row)} onClick={rowClick(key)}>
                    {columns.map((column) => (
                      <td
                        key={column.key}
                        className={cellClass(column)}
                        style={
                          column.padStart ? { paddingInlineStart: column.padStart } : undefined
                        }
                      >
                        {column.numeric && typeof row[column.key] === "string" ? (
                          <NumericText>{row[column.key] as string}</NumericText>
                        ) : (
                          (row[column.key] ?? "—")
                        )}
                      </td>
                    ))}
                  </tr>
                  {openKey === key && renderDetailRows ? (
                    renderDetailRows(row, detailId)
                  ) : openKey === key && renderDetail ? (
                    <tr className={styles.detailRow} id={detailId}>
                      <td colSpan={columns.length}>
                        <div className={styles.detail}>{renderDetail(row)}</div>
                      </td>
                    </tr>
                  ) : null}
                </Fragment>
              );
            })
          )}
        </tbody>
      </table>
    </div>
  );
}
