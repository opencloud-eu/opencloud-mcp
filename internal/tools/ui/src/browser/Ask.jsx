// what the browser asks before it changes a folder or the trash: a name for a new folder or a
// renamed item, or whether to delete; the host's own prompt before a tool shows only its arguments
// as JSON
import { useRef, useState } from "react";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { base, dir } from "./files";

const join = (folder, name) => (folder ? `${folder}/${name}` : name);

// a name typed for a file or folder, which stays in its folder
function Naming({ title, label, start, done, call }) {
  const [name, setName] = useState(start);
  const field = useRef(null);
  const typed = name.trim();
  const fine = typed && !typed.includes("/") && typed !== start;

  const submit = (e) => {
    e.preventDefault();
    if (fine) {
      call(typed);
    }
  };

  return (
    <Dialog open onOpenChange={(open) => !open && done()}>
      <DialogContent initialFocus={field}>
        <form onSubmit={submit} className="grid gap-4">
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
          </DialogHeader>
          <Input ref={field} aria-label="Name" value={name} onChange={(e) => setName(e.target.value)} />
          {typed.includes("/") && <p className="text-on-error-container">A name has no slash.</p>}
          <DialogFooter>
            <DialogClose render={<Button variant="outline" />}>Cancel</DialogClose>
            <Button type="submit" disabled={!fine}>
              {label}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// whether to delete, which the user confirms
function Deleting({ title, about, label, done, run }) {
  return (
    <AlertDialog open onOpenChange={(open) => !open && done()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{about}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <AlertDialogAction variant="destructive" onClick={run}>
            {label}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

// asked is what a click asks for, a kind with the space and the path it is about, the key of an
// item in the trash, the space's name to empty its trash; done closes it, call runs the tool that
// answers it
export default function Ask({ asked, done, call }) {
  const { kind, space, path, key } = asked;
  const run = (name, args) => {
    done();
    call(name, args);
  };

  switch (kind) {
    case "folder":
      return (
        <Naming
          title="New folder"
          label="Create"
          start=""
          done={done}
          call={(name) => run("create_folder", { space, path: join(path, name) })}
        />
      );
    case "rename":
      return (
        <Naming
          title={`Rename ${base(path)}`}
          label="Rename"
          start={base(path)}
          done={done}
          call={(name) => run("move_item", { space, path, to: join(dir(path), name) })}
        />
      );
    case "delete":
      return (
        <Deleting
          title={`Delete ${base(path)}?`}
          about="It goes to the trash of its space, from where it can be restored."
          label="Delete"
          done={done}
          run={() => run("delete_item", { space, path })}
        />
      );
    case "purge":
      return (
        <Deleting
          title={`Delete ${base(path)} for good?`}
          about="It leaves the trash and cannot be restored."
          label="Delete for good"
          done={done}
          run={() => run("delete_from_trash", { space, key })}
        />
      );
    case "empty":
      return (
        <Deleting
          title={`Empty the trash of ${path}?`}
          about="Everything in it is deleted for good and cannot be restored."
          label="Empty trash"
          done={done}
          run={() => run("empty_trash", { space })}
        />
      );
    default:
      return null;
  }
}
