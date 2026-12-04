// a view's states around its content: waiting for the tool's result, or what went wrong instead
import { Spinner } from "@/components/ui/spinner";

export default function ViewFrame({ ready, error, waiting, children }) {
  if (error) {
    return (
      <p role="alert" className="flex items-center gap-2 rounded-lg bg-error-container px-4 py-3 text-on-error-container">
        {error}
      </p>
    );
  }
  if (ready) {
    return children;
  }
  return (
    <p className="flex items-center gap-2 px-4 py-3 text-muted-foreground">
      <Spinner aria-label={waiting} /> {waiting}
    </p>
  );
}
