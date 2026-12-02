import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { toast } from "sonner";

import { errorMessage } from "@/lib/api";
import { useMeta } from "@/lib/meta";

import { useAuth } from "./context";

/** Signs in to the shared sample account, when the server offers one. */
export function useDemoLogin() {
  const { login } = useAuth();
  const { demo } = useMeta();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);

  async function enter() {
    if (!demo) return;
    setBusy(true);
    try {
      await login(demo.email, demo.password);
      navigate("/home");
    } catch (err) {
      toast.error(errorMessage(err));
      setBusy(false);
    }
  }
  return { available: demo !== null, busy, enter };
}
