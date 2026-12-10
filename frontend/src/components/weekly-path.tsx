import { ListRow, ListSection } from "@/components/list";

/** The intentions of this week, shown on Today and at the campfire (rule Q33). */
export function WeeklyPath({ title, path }: { title: string; path: string[] }) {
  return (
    <ListSection title={title}>
      {path.map((intention, index) => (
        <ListRow key={index} title={intention} />
      ))}
    </ListSection>
  );
}
