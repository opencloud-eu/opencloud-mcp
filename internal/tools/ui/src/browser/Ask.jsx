// what the browser asks before it changes a folder or the trash: a name for a new folder or a
// renamed item, or whether to delete; the host's own prompt before a tool shows only its arguments
// as JSON
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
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

// the tool that answers each kind of question, which the browser offers only where the server has it
export const answers = {
  folder: "create_folder",
  rename: "move_item",
  delete: "delete_item",
  purge: "delete_from_trash",
  empty: "empty_trash",
};

const join = (folder, name) => (folder ? `${folder}/${name}` : name);

// a name typed for a file or folder, which stays in its folder
function Naming({ title, label, start, done, call }) {
  const { t } = useTranslation();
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
          <Input ref={field} aria-label={t("ask.name")} value={name} onChange={(e) => setName(e.target.value)} />
          {typed.includes("/") && <p className="text-on-error-container">{t("ask.noSlash")}</p>}
          <DialogFooter>
            <DialogClose render={<Button variant="outline" />}>{t("common.cancel")}</DialogClose>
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
  const { t } = useTranslation();
  return (
    <AlertDialog open onOpenChange={(open) => !open && done()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{about}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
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
  const { t } = useTranslation();
  const { kind, space, path, key } = asked;
  const run = (name, args) => {
    done();
    call(name, args);
  };

  switch (kind) {
    case "folder":
      return (
        <Naming
          title={t("ask.newFolder")}
          label={t("ask.create")}
          start=""
          done={done}
          call={(name) => run(answers.folder, { space, path: join(path, name) })}
        />
      );
    case "rename":
      return (
        <Naming
          title={t("ask.rename", { name: base(path) })}
          label={t("ask.renameAction")}
          start={base(path)}
          done={done}
          call={(name) => run(answers.rename, { space, path, to: join(dir(path), name) })}
        />
      );
    case "delete":
      return (
        <Deleting
          title={t("ask.delete", { name: base(path) })}
          about={t("ask.deleteAbout")}
          label={t("ask.deleteAction")}
          done={done}
          run={() => run(answers.delete, { space, path })}
        />
      );
    case "purge":
      return (
        <Deleting
          title={t("ask.purge", { name: base(path) })}
          about={t("ask.purgeAbout")}
          label={t("ask.purgeAction")}
          done={done}
          run={() => run(answers.purge, { space, key })}
        />
      );
    case "empty":
      return (
        <Deleting
          title={t("ask.empty", { name: path })}
          about={t("ask.emptyAbout")}
          label={t("ask.emptyAction")}
          done={done}
          run={() => run(answers.empty, { space })}
        />
      );
    default:
      return null;
  }
}
